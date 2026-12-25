package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	moveToUploading = `UPDATE meetings SET status = 'uploading', finished_at = $2 WHERE id = $1 AND status IN ('recording', 'paused')`
	insertSegments  = `INSERT INTO recording_segments (meeting_id, segment, chunks, end_offset_ms, missing_chunks)
		SELECT $1, d.segment, d.chunks, d.end_offset_ms, ARRAY(SELECT jsonb_array_elements_text(d.missing::jsonb)::int)
		FROM unnest($2::int[], $3::int[], $4::bigint[], $5::text[]) AS d(segment, chunks, end_offset_ms, missing)
		ON CONFLICT (meeting_id, segment) DO NOTHING`
	countUndeclaredChunks = `SELECT count(*) FROM audio_chunks c
		WHERE c.meeting_id = $1 AND NOT EXISTS (
			SELECT 1 FROM recording_segments rs WHERE rs.meeting_id = c.meeting_id AND rs.segment = c.segment AND c.number <= rs.chunks)`
	countMisplacedSegmentEnds = `SELECT count(*) FROM recording_segments rs
		WHERE rs.meeting_id = $1 AND (
			rs.end_offset_ms < (SELECT max(c.offset_ms) FROM audio_chunks c WHERE c.meeting_id = rs.meeting_id AND c.segment = rs.segment)
			OR rs.end_offset_ms > (SELECT extract(epoch FROM $2::timestamptz - rc.confirmed_at) * 1000
				FROM recording_confirmations rc WHERE rc.meeting_id = rs.meeting_id))`
	moveToRecorded = `UPDATE meetings SET status = 'recorded', audio_state = 'available', recorded_at = $2
		WHERE id = $1 AND status = 'uploading' AND NOT EXISTS (
			SELECT 1 FROM recording_segments rs WHERE rs.meeting_id = meetings.id AND rs.chunks - cardinality(rs.missing_chunks) >
				(SELECT count(*) FROM audio_chunks c WHERE c.meeting_id = rs.meeting_id AND c.segment = rs.segment))`
)

// FinishRecording keeps the declared segments of the recording, closes its open pause at finish.At, and
// moves the Recording or Paused meeting to Uploading, or to Recorded when it holds every declared chunk,
// in one transaction within the scope of its Organization, which also stores finish.Record. A meeting
// already Uploading or Recorded is returned unchanged and nothing is stored. It returns
// meetings.ErrMeetingNotFound, a meetings.StateRefusal of meetings.ErrMeetingNotFinishable naming the
// current state, and meetings.ErrDeclarationMismatch when a held chunk is not covered by the declared
// segments or meetings.ErrSegmentEndMismatch when a segment ends before its last chunk held or after
// finish.At, in which cases nothing changes.
func (s *Store) FinishRecording(ctx context.Context, finish meetings.NewFinish) (meetings.Meeting, error) {
	var finished meetings.Meeting
	err := s.inScope(ctx, activeOrganizationScope(finish.Organization), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, moveToUploading, string(finish.Meeting), finish.At)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			if err := keepFinish(ctx, tx, finish); err != nil {
				return err
			}
		} else if err := refuseUnlessFinished(ctx, tx, finish.Meeting); err != nil {
			return err
		}
		finished, err = scanMeeting(tx.QueryRow(ctx, selectMeeting, string(finish.Meeting)))
		return err
	})
	if err != nil {
		return meetings.Meeting{}, fmt.Errorf("finish recording: %w", err)
	}
	return finished, nil
}

func keepFinish(ctx context.Context, tx pgx.Tx, finish meetings.NewFinish) error {
	if _, err := tx.Exec(ctx, closeOpenPause, string(finish.Meeting), finish.At); err != nil {
		return err
	}
	if err := keepSegments(ctx, tx, finish.Meeting, finish.Segments); err != nil {
		return err
	}
	var undeclared int
	if err := tx.QueryRow(ctx, countUndeclaredChunks, string(finish.Meeting)).Scan(&undeclared); err != nil {
		return err
	}
	if undeclared > 0 {
		return meetings.ErrDeclarationMismatch
	}
	var misplaced int
	if err := tx.QueryRow(ctx, countMisplacedSegmentEnds, string(finish.Meeting), finish.At).Scan(&misplaced); err != nil {
		return err
	}
	if misplaced > 0 {
		return meetings.ErrSegmentEndMismatch
	}
	if err := completeRecording(ctx, tx, finish.Meeting, finish.At, finish.Transcribe); err != nil {
		return err
	}
	return insertMeetingRecord(ctx, tx, finish.Record)
}

func keepSegments(ctx context.Context, tx pgx.Tx, meeting meetings.MeetingID, declarations []meetings.SegmentDeclaration) error {
	segments := make([]int, len(declarations))
	chunks := make([]int, len(declarations))
	ends := make([]int64, len(declarations))
	missing := make([]string, len(declarations))
	for i, declared := range declarations {
		segments[i], chunks[i], ends[i] = declared.Segment, declared.Chunks, declared.End.Milliseconds()
		encoded, err := json.Marshal(append([]int{}, declared.Missing...))
		if err != nil {
			return err
		}
		missing[i] = string(encoded)
	}
	_, err := tx.Exec(ctx, insertSegments, string(meeting), segments, chunks, ends, missing)
	return err
}

func completeRecording(ctx context.Context, tx pgx.Tx, meeting meetings.MeetingID, at time.Time, transcribe bool) error {
	tag, err := tx.Exec(ctx, moveToRecorded, string(meeting), at)
	if err != nil || tag.RowsAffected() != 1 || !transcribe {
		return err
	}
	return requestTranscript(ctx, tx, meeting, at)
}

func refuseUnlessFinished(ctx context.Context, tx pgx.Tx, id meetings.MeetingID) error {
	var status string
	err := tx.QueryRow(ctx, meetingStatus, string(id)).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return meetings.ErrMeetingNotFound
	}
	if err != nil {
		return err
	}
	switch meetings.Status(status) {
	case meetings.StatusUploading, meetings.StatusRecorded:
		return nil
	default:
		return meetings.StateRefusal{Refusal: meetings.ErrMeetingNotFinishable, Current: meetings.Status(status)}
	}
}

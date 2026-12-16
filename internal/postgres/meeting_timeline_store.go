package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	selectSegmentSpans = `SELECT min(c.offset_ms), rs.end_offset_ms
		FROM recording_segments rs JOIN audio_chunks c ON c.meeting_id = rs.meeting_id AND c.segment = rs.segment
		WHERE rs.meeting_id = $1
		GROUP BY rs.segment, rs.end_offset_ms`
	selectPauseSpans = `SELECT p.paused_at, p.resumed_at, rc.confirmed_at
		FROM recording_pauses p JOIN recording_confirmations rc ON rc.meeting_id = p.meeting_id
		WHERE p.meeting_id = $1 AND p.resumed_at IS NOT NULL`
	selectRecordingEnd = `SELECT (extract(epoch FROM mt.finished_at - rc.confirmed_at) * 1000)::bigint
		FROM meetings mt JOIN recording_confirmations rc ON rc.meeting_id = mt.id
		WHERE mt.id = $1`
)

// RecordingTimeline returns the Timeline of the finished recording of the meeting of organization, within
// the scope of that Organization. A segment starts at its first chunk held and ends where the finish
// declared; a segment with no chunk held yet is left out. Pauses are counted from the confirmation that
// started the recording. The recording ends when it was finished, and no later than its deadline.
func (s *Store) RecordingTimeline(
	ctx context.Context, organization organizations.ID, meeting meetings.MeetingID,
) (meetings.Timeline, error) {
	var timeline meetings.Timeline
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		var err error
		if timeline.Segments, err = segmentSpans(ctx, tx, meeting); err != nil {
			return err
		}
		if timeline.Pauses, err = pauseSpans(ctx, tx, meeting); err != nil {
			return err
		}
		timeline.End, err = recordingEnd(ctx, tx, meeting)
		return err
	})
	if err != nil {
		return meetings.Timeline{}, fmt.Errorf("read recording timeline: %w", err)
	}
	return timeline, nil
}

func segmentSpans(ctx context.Context, tx pgx.Tx, meeting meetings.MeetingID) ([]meetings.Span, error) {
	rows, err := tx.Query(ctx, selectSegmentSpans, string(meeting))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (meetings.Span, error) {
		var start, end int64
		err := row.Scan(&start, &end)
		return meetings.Span{Start: time.Duration(start) * time.Millisecond, End: time.Duration(end) * time.Millisecond}, err
	})
}

func pauseSpans(ctx context.Context, tx pgx.Tx, meeting meetings.MeetingID) ([]meetings.Span, error) {
	rows, err := tx.Query(ctx, selectPauseSpans, string(meeting))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (meetings.Span, error) {
		var pausedAt, resumedAt, startedAt time.Time
		err := row.Scan(&pausedAt, &resumedAt, &startedAt)
		return meetings.Span{Start: pausedAt.Sub(startedAt), End: resumedAt.Sub(startedAt)}, err
	})
}

func recordingEnd(ctx context.Context, tx pgx.Tx, meeting meetings.MeetingID) (time.Duration, error) {
	var end *int64
	if err := tx.QueryRow(ctx, selectRecordingEnd, string(meeting)).Scan(&end); err != nil {
		return 0, err
	}
	if end == nil {
		return 0, nil
	}
	return min(time.Duration(*end)*time.Millisecond, meetings.RecordingLimit), nil
}

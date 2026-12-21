package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	lockMeetingForTakeover = `SELECT 1 FROM meetings WHERE id = $1 FOR NO KEY UPDATE`
	replaceDeviceSecret    = `UPDATE recording_devices d SET secret_hash = $2 FROM meetings mt
	WHERE d.meeting_id = mt.id AND mt.id = $1 AND mt.status IN ('recording', 'paused')`
	selectOpenChunks = `SELECT c.segment, c.number, c.offset_ms FROM audio_chunks c
	WHERE c.meeting_id = $1 AND NOT EXISTS (
		SELECT 1 FROM recording_segments rs WHERE rs.meeting_id = c.meeting_id AND rs.segment = c.segment)`
	selectNextSegment = `SELECT coalesce(max(segment), 0) + 1 FROM recording_segments WHERE meeting_id = $1`
)

// TakeOverRecording replaces the recording device secret hash of the Recording or Paused meeting, closes
// the segments the previous device left open at the chunks held, and stores takeover.Record, in one
// transaction within the scope of its Organization. It returns the first segment number the new device
// may use, meetings.ErrMeetingNotFound, or a meetings.StateRefusal of meetings.ErrMeetingNotAcceptingAudio
// naming the current state.
func (s *Store) TakeOverRecording(ctx context.Context, takeover meetings.NewTakeover) (int, error) {
	var next int
	err := s.inScope(ctx, activeOrganizationScope(takeover.Organization), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lockMeetingForTakeover, string(takeover.Meeting)); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, replaceDeviceSecret, string(takeover.Meeting), takeover.DeviceSecretHash[:])
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return refusedTransition(ctx, tx, takeover.Meeting, meetings.ErrMeetingNotAcceptingAudio)
		}
		if err := closeOpenSegments(ctx, tx, takeover.Meeting); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, selectNextSegment, string(takeover.Meeting)).Scan(&next); err != nil {
			return err
		}
		return insertMeetingRecord(ctx, tx, takeover.Record)
	})
	if err != nil {
		return 0, fmt.Errorf("take over recording: %w", err)
	}
	return next, nil
}

func closeOpenSegments(ctx context.Context, tx pgx.Tx, meeting meetings.MeetingID) error {
	rows, err := tx.Query(ctx, selectOpenChunks, string(meeting))
	if err != nil {
		return err
	}
	held, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (meetings.HeldChunk, error) {
		var chunk meetings.HeldChunk
		var offset int64
		err := row.Scan(&chunk.Segment, &chunk.Number, &offset)
		chunk.Offset = time.Duration(offset) * time.Millisecond
		return chunk, err
	})
	if err != nil {
		return err
	}
	return keepSegments(ctx, tx, meeting, meetings.DeclarationOf(held))
}

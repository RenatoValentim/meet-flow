package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	selectOverdueRecordings = `SELECT mt.organization_id::text, mt.id::text
		FROM meetings mt JOIN recording_confirmations rc ON rc.meeting_id = mt.id
		WHERE rc.confirmed_at <= $1`
	selectMeetingOrganizer = `SELECT m.user_id::text FROM meetings mt JOIN memberships m ON m.id = mt.organizer_membership_id
		WHERE mt.id = $1`
	selectHeldChunks = `SELECT segment, number, offset_ms FROM audio_chunks WHERE meeting_id = $1`
)

// OverdueRecordings returns the Recording and Paused meetings of every Organization whose recording
// started at or before startedBy, within the platform scope, which shows only those meetings.
func (s *Store) OverdueRecordings(ctx context.Context, startedBy time.Time) ([]meetings.OverdueRecording, error) {
	var overdue []meetings.OverdueRecording
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectOverdueRecordings, startedBy)
		if err != nil {
			return err
		}
		overdue, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (meetings.OverdueRecording, error) {
			var recording meetings.OverdueRecording
			err := row.Scan((*string)(&recording.Organization), (*string)(&recording.Meeting))
			return recording, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("select overdue recordings: %w", err)
	}
	return overdue, nil
}

// RecordingToStop returns the Meeting Organizer's User and every chunk held for the meeting of
// organization, within the scope of that Organization, or meetings.ErrMeetingNotFound.
func (s *Store) RecordingToStop(
	ctx context.Context, organization organizations.ID, meeting meetings.MeetingID,
) (meetings.StoppingRecording, error) {
	var stopping meetings.StoppingRecording
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, selectMeetingOrganizer, string(meeting)).Scan((*string)(&stopping.Organizer)); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, selectHeldChunks, string(meeting))
		if err != nil {
			return err
		}
		stopping.Chunks, err = collectHeldChunks(rows)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return meetings.StoppingRecording{}, meetings.ErrMeetingNotFound
	}
	if err != nil {
		return meetings.StoppingRecording{}, fmt.Errorf("read recording to stop: %w", err)
	}
	return stopping, nil
}

// HeldChunks returns the position of every chunk held for the meeting of organization, within the scope of
// that Organization.
func (s *Store) HeldChunks(
	ctx context.Context, organization organizations.ID, meeting meetings.MeetingID,
) ([]meetings.HeldChunk, error) {
	var held []meetings.HeldChunk
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectHeldChunks, string(meeting))
		if err != nil {
			return err
		}
		held, err = collectHeldChunks(rows)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read held chunks: %w", err)
	}
	return held, nil
}

func collectHeldChunks(rows pgx.Rows) ([]meetings.HeldChunk, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (meetings.HeldChunk, error) {
		var chunk meetings.HeldChunk
		var offset int64
		err := row.Scan(&chunk.Segment, &chunk.Number, &offset)
		chunk.Offset = time.Duration(offset) * time.Millisecond
		return chunk, err
	})
}

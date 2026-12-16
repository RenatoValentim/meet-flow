package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	updateMeeting = `UPDATE meetings SET title = $2, agenda = $3, scheduled_at = $4, confidential = $5 WHERE id = $1 AND status IN ('scheduled', 'recording', 'paused')`
	cancelMeeting = `UPDATE meetings SET status = 'cancelled' WHERE id = $1 AND status = 'scheduled'`
	meetingStatus = `SELECT status FROM meetings WHERE id = $1`
)

// UpdateMeeting changes a Scheduled, Recording, or Paused meeting within one transaction. Once recording has
// started it also stores update's Audit Record in that transaction; while the meeting is Scheduled it
// stores none. It returns meetings.ErrMeetingCancelled when the meeting was cancelled and
// meetings.ErrMeetingNotFound when the Organization has no such meeting.
func (s *Store) UpdateMeeting(ctx context.Context, update meetings.MeetingUpdate) (meetings.Meeting, error) {
	changed, err := s.changeMeeting(ctx, update.Organization, update.ID,
		func(tx pgx.Tx) (int64, error) {
			tag, err := tx.Exec(ctx, updateMeeting, string(update.ID), update.Title, update.Agenda, update.ScheduledAt, update.Confidential)
			return tag.RowsAffected(), err
		},
		func(tx pgx.Tx) error { return recordMeetingChange(ctx, tx, update.Record) })
	if err != nil {
		return meetings.Meeting{}, fmt.Errorf("update meeting: %w", err)
	}
	return changed, nil
}

// CancelMeeting cancels a Scheduled meeting and stores its Audit Record in one transaction. It returns
// meetings.ErrMeetingCancelled when the meeting was cancelled, meetings.ErrMeetingNotScheduled once
// recording started, and meetings.ErrMeetingNotFound when the Organization has no such meeting.
func (s *Store) CancelMeeting(ctx context.Context, cancellation meetings.MeetingCancellation) (meetings.Meeting, error) {
	changed, err := s.changeMeeting(ctx, cancellation.Organization, cancellation.ID,
		func(tx pgx.Tx) (int64, error) {
			tag, err := tx.Exec(ctx, cancelMeeting, string(cancellation.ID))
			return tag.RowsAffected(), err
		},
		func(tx pgx.Tx) error { return insertMeetingRecord(ctx, tx, cancellation.Record) })
	if err != nil {
		return meetings.Meeting{}, fmt.Errorf("cancel meeting: %w", err)
	}
	return changed, nil
}

func (s *Store) changeMeeting(
	ctx context.Context, organization organizations.ID, id meetings.MeetingID,
	change func(tx pgx.Tx) (int64, error), record func(tx pgx.Tx) error,
) (meetings.Meeting, error) {
	var changed meetings.Meeting
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		rows, err := change(tx)
		if err != nil {
			return err
		}
		if rows != 1 {
			return refusedMeetingChange(ctx, tx, id)
		}
		if err := record(tx); err != nil {
			return err
		}
		changed, err = scanMeeting(tx.QueryRow(ctx, selectMeeting, string(id)))
		return err
	})
	return changed, err
}

func refusedMeetingChange(ctx context.Context, tx pgx.Tx, id meetings.MeetingID) error {
	var status string
	err := tx.QueryRow(ctx, meetingStatus, string(id)).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return meetings.ErrMeetingNotFound
	}
	if err != nil {
		return err
	}
	if meetings.Status(status) == meetings.StatusCancelled {
		return meetings.ErrMeetingCancelled
	}
	return meetings.ErrMeetingNotScheduled
}

package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	moveToPaused   = `UPDATE meetings SET status = 'paused' WHERE id = $1 AND status = 'recording'`
	moveToResumed  = `UPDATE meetings SET status = 'recording' WHERE id = $1 AND status = 'paused'`
	insertPause    = `INSERT INTO recording_pauses (id, meeting_id, paused_at) VALUES ($1, $2, $3)`
	closeOpenPause = `UPDATE recording_pauses SET resumed_at = $2 WHERE meeting_id = $1 AND resumed_at IS NULL`
)

// PauseRecording moves the Recording meeting to Paused and opens a pause starting at pause.At, in one
// transaction and with no Audit Record. It returns meetings.ErrMeetingNotFound, or a
// meetings.StateRefusal of meetings.ErrMeetingNotRecording naming the current state.
func (s *Store) PauseRecording(ctx context.Context, pause meetings.RecordingTransition) (meetings.Meeting, error) {
	changed, err := s.transition(ctx, pause, moveToPaused, meetings.ErrMeetingNotRecording, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertPause, pause.ID, string(pause.Meeting), pause.At)
		return err
	})
	if err != nil {
		return meetings.Meeting{}, fmt.Errorf("pause recording: %w", err)
	}
	return changed, nil
}

// ResumeRecording moves the Paused meeting to Recording and closes its open pause at resume.At, in one
// transaction and with no Audit Record. It returns meetings.ErrMeetingNotFound, or a
// meetings.StateRefusal of meetings.ErrMeetingNotPaused naming the current state.
func (s *Store) ResumeRecording(ctx context.Context, resume meetings.RecordingTransition) (meetings.Meeting, error) {
	changed, err := s.transition(ctx, resume, moveToResumed, meetings.ErrMeetingNotPaused, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, closeOpenPause, string(resume.Meeting), resume.At)
		return err
	})
	if err != nil {
		return meetings.Meeting{}, fmt.Errorf("resume recording: %w", err)
	}
	return changed, nil
}

func (s *Store) transition(
	ctx context.Context, change meetings.RecordingTransition, move string, refusal error, keepTimes func(tx pgx.Tx) error,
) (meetings.Meeting, error) {
	var changed meetings.Meeting
	err := s.inScope(ctx, activeOrganizationScope(change.Organization), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, move, string(change.Meeting))
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return refusedTransition(ctx, tx, change.Meeting, refusal)
		}
		if err := keepTimes(tx); err != nil {
			return err
		}
		changed, err = scanMeeting(tx.QueryRow(ctx, selectMeeting, string(change.Meeting)))
		return err
	})
	return changed, err
}

func refusedTransition(ctx context.Context, tx pgx.Tx, id meetings.MeetingID, refusal error) error {
	var status string
	err := tx.QueryRow(ctx, meetingStatus, string(id)).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return meetings.ErrMeetingNotFound
	}
	if err != nil {
		return err
	}
	return meetings.StateRefusal{Refusal: refusal, Current: meetings.Status(status)}
}

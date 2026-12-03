package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	deleteParticipant = `DELETE FROM meeting_participants WHERE meeting_id = $1 AND id = $2`
	foreignKeyFailure = "23503"
)

// RemoveParticipant removes the participant from the meeting of organization, within the scope of that
// Organization. When the meeting is no longer Scheduled, change is stored in the same transaction. It
// returns meetings.ErrParticipantNotListed when the meeting has no such participant, and
// meetings.ErrParticipantRecorded when the participant was marked present at the start of recording.
func (s *Store) RemoveParticipant(
	ctx context.Context, organization organizations.ID, meeting meetings.MeetingID, participant meetings.ParticipantID,
	change audit.Record,
) error {
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lockMeetingParticipants, string(meeting)); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, deleteParticipant, string(meeting), string(participant))
		if err != nil {
			return recordedParticipant(err)
		}
		if tag.RowsAffected() != 1 {
			return meetings.ErrParticipantNotListed
		}
		return recordMeetingChange(ctx, tx, change)
	})
	if err != nil {
		return fmt.Errorf("remove participant: %w", err)
	}
	return nil
}

func recordedParticipant(err error) error {
	var failure *pgconn.PgError
	if errors.As(err, &failure) && failure.Code == foreignKeyFailure {
		return meetings.ErrParticipantRecorded
	}
	return err
}

package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	lockMeetingParticipants = `SELECT pg_advisory_xact_lock(hashtext($1))`
	selectActiveMembership  = `SELECT EXISTS (SELECT 1 FROM memberships WHERE id = $1 AND status = 'active')`
	selectParticipantCount  = `SELECT count(*), COALESCE(bool_or(membership_id = $2), false)
		FROM meeting_participants WHERE meeting_id = $1`
	insertParticipant = `INSERT INTO meeting_participants (meeting_id, membership_id, name, role, created_at)
		SELECT mt.id, $2, $3, $4, $5 FROM meetings mt WHERE mt.id = $1
		RETURNING id::text`
	selectParticipantID = `SELECT id::text FROM meeting_participants WHERE meeting_id = $1 AND membership_id = $2`
	selectParticipants  = `SELECT p.id::text, COALESCE(p.membership_id::text, ''), COALESCE(p.name, m.name, ''), p.role
		FROM meeting_participants p LEFT JOIN memberships m ON m.id = p.membership_id
		WHERE p.meeting_id = $1 ORDER BY p.created_at, p.id`
	selectIsParticipant = `SELECT EXISTS (SELECT 1 FROM meeting_participants WHERE meeting_id = $1 AND membership_id = $2)`
)

// AddParticipant adds participant to the meeting of organization within the scope of that
// Organization and returns it with its identifier. An internal participant must be an active
// Membership of the Organization, and one that is already there is returned unchanged. When the
// meeting is no longer Scheduled, change is stored in the same transaction. It returns
// meetings.ErrMeetingNotFound, meetings.ErrParticipantNotFound, or meetings.ErrTooManyParticipants.
func (s *Store) AddParticipant(
	ctx context.Context, organization organizations.ID, meeting meetings.MeetingID, participant meetings.Participant,
	createdAt time.Time, change audit.Record,
) (meetings.Participant, error) {
	added := participant
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lockMeetingParticipants, string(meeting)); err != nil {
			return err
		}
		if err := requireActiveMembership(ctx, tx, participant); err != nil {
			return err
		}
		count, already, err := countParticipants(ctx, tx, meeting, participant)
		if err != nil {
			return err
		}
		if already {
			return tx.QueryRow(ctx, selectParticipantID, string(meeting), string(participant.Membership)).Scan(&added.ID)
		}
		if count >= meetings.MaxParticipants {
			return meetings.ErrTooManyParticipants
		}
		err = tx.QueryRow(ctx, insertParticipant, string(meeting), nullable(string(participant.Membership)),
			nullable(participant.Name), participant.Role, createdAt).Scan(&added.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return meetings.ErrMeetingNotFound
		}
		if err != nil {
			return err
		}
		return recordMeetingChange(ctx, tx, change)
	})
	if err != nil {
		return meetings.Participant{}, fmt.Errorf("add participant: %w", err)
	}
	return added, nil
}

func requireActiveMembership(ctx context.Context, tx pgx.Tx, participant meetings.Participant) error {
	if participant.Membership == "" {
		return nil
	}
	var active bool
	if err := tx.QueryRow(ctx, selectActiveMembership, string(participant.Membership)).Scan(&active); err != nil {
		return err
	}
	if !active {
		return meetings.ErrParticipantNotFound
	}
	return nil
}

func countParticipants(
	ctx context.Context, tx pgx.Tx, meeting meetings.MeetingID, participant meetings.Participant,
) (int, bool, error) {
	var count int
	var already bool
	err := tx.QueryRow(ctx, selectParticipantCount, string(meeting), nullable(string(participant.Membership))).
		Scan(&count, &already)
	return count, already, err
}

func nullable(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// ListParticipants returns the participants of the meeting of organization in the order they were
// added, within the scope of that Organization.
func (s *Store) ListParticipants(
	ctx context.Context, organization organizations.ID, meeting meetings.MeetingID,
) ([]meetings.Participant, error) {
	listed := []meetings.Participant{}
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectParticipants, string(meeting))
		if err != nil {
			return err
		}
		listed, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (meetings.Participant, error) {
			var participant meetings.Participant
			err := row.Scan(&participant.ID, (*string)(&participant.Membership), &participant.Name, &participant.Role)
			return participant, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list participants: %w", err)
	}
	return listed, nil
}

// IsParticipant tells whether membership is an internal participant of the meeting of organization,
// within the scope of that Organization.
func (s *Store) IsParticipant(
	ctx context.Context, organization organizations.ID, meeting meetings.MeetingID, membership directory.MembershipID,
) (bool, error) {
	var found bool
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectIsParticipant, string(meeting), string(membership)).Scan(&found)
	})
	if err != nil {
		return false, fmt.Errorf("check participant: %w", err)
	}
	return found, nil
}

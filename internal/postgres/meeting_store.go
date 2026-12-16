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
	insertMeeting = `INSERT INTO meetings (id, department_id, organizer_membership_id, title, agenda, scheduled_at, status, created_at, confidential)
		SELECT $1, d.id, m.id, $4, $5, $6, $8, $7, $9
		FROM departments d JOIN memberships m ON m.id = $3
		WHERE d.id = $2 AND d.status = 'active'`
	meetingColumns = `SELECT mt.id::text, mt.organization_id::text, mt.department_id::text, mt.organizer_membership_id::text,
			mt.title, mt.agenda, mt.scheduled_at, mt.status, o.time_zone, mt.confidential, mt.created_at, mt.audio_state, mt.recorded_at,
			rc.confirmed_at
		FROM meetings mt
		JOIN organizations o ON o.id = mt.organization_id
		LEFT JOIN recording_confirmations rc ON rc.meeting_id = mt.id`
	selectMeeting  = meetingColumns + ` WHERE mt.id = $1`
	selectMeetings = meetingColumns + ` WHERE mt.organization_id = $1`
)

// CreateMeeting stores meeting as Scheduled within the scope of its Organization and returns it with
// the Organization time zone. It returns meetings.ErrDepartmentInactive when the Department is
// inactive or not visible from that Organization.
func (s *Store) CreateMeeting(ctx context.Context, meeting meetings.NewMeeting) (meetings.Meeting, error) {
	var created meetings.Meeting
	err := s.inScope(ctx, activeOrganizationScope(meeting.Organization), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, insertMeeting, string(meeting.ID), string(meeting.Department), string(meeting.Organizer),
			meeting.Title, meeting.Agenda, meeting.ScheduledAt, meeting.CreatedAt, string(meetings.StatusScheduled), meeting.Confidential)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return meetings.ErrDepartmentInactive
		}
		created, err = scanMeeting(tx.QueryRow(ctx, selectMeeting, string(meeting.ID)))
		return err
	})
	if err != nil {
		return meetings.Meeting{}, fmt.Errorf("create meeting: %w", err)
	}
	return created, nil
}

// FindMeeting returns the meeting id of organization, within the scope of that Organization, or
// meetings.ErrMeetingNotFound.
func (s *Store) FindMeeting(ctx context.Context, organization organizations.ID, id meetings.MeetingID) (meetings.Meeting, error) {
	var found meetings.Meeting
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		var err error
		found, err = scanMeeting(tx.QueryRow(ctx, selectMeeting, string(id)))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return meetings.Meeting{}, meetings.ErrMeetingNotFound
	}
	if err != nil {
		return meetings.Meeting{}, fmt.Errorf("find meeting: %w", err)
	}
	return found, nil
}

// ListMeetings returns every meeting of organization, within the scope of that Organization, in no
// particular order.
func (s *Store) ListMeetings(ctx context.Context, organization organizations.ID) ([]meetings.Meeting, error) {
	var listed []meetings.Meeting
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectMeetings, string(organization))
		if err != nil {
			return err
		}
		listed, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (meetings.Meeting, error) { return scanMeeting(row) })
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list meetings: %w", err)
	}
	return listed, nil
}

func scanMeeting(row pgx.Row) (meetings.Meeting, error) {
	var meeting meetings.Meeting
	var audioState *string
	err := row.Scan((*string)(&meeting.ID), (*string)(&meeting.Organization), (*string)(&meeting.Department),
		(*string)(&meeting.Organizer), &meeting.Title, &meeting.Agenda, &meeting.ScheduledAt, (*string)(&meeting.Status),
		&meeting.TimeZone, &meeting.Confidential, &meeting.CreatedAt, &audioState, &meeting.RecordedAt, &meeting.RecordingStartedAt)
	if audioState != nil {
		meeting.AudioState = meetings.AudioState(*audioState)
	}
	return meeting, err
}

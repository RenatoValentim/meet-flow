package meetings

import (
	"context"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	fieldTitle       = "title"
	fieldAgenda      = "agenda"
	fieldScheduledAt = "scheduled_at"
)

// MeetingUpdate is the new title, agenda, and scheduled time (in UTC) of a Scheduled or Recording
// meeting, with the Audit Record of the change.
type MeetingUpdate struct {
	Organization organizations.ID
	ID           MeetingID
	Title        string
	Agenda       string
	ScheduledAt  *time.Time
	Record       audit.Record
}

// MeetingCancellation cancels a Scheduled meeting, with the Audit Record of the cancellation.
type MeetingCancellation struct {
	Organization organizations.ID
	ID           MeetingID
	Record       audit.Record
}

// Edit changes the title, agenda, and scheduled time of a Scheduled or Recording meeting of Organization id and
// records the names of the changed fields. An edit that changes nothing stores nothing. It returns
// ErrMeetingNotFound for a meeting member may not read, ErrAccessDenied for one member may read but
// not edit, ErrMeetingCancelled once it was cancelled, ErrInvalidTitle, or ErrInvalidAgenda.
func (s *Service) Edit(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, changes Changes,
) (Meeting, error) {
	found, err := s.changeable(ctx, member, id, rawMeeting, ActionEdit)
	if err != nil {
		return Meeting{}, err
	}
	record, err := s.meetingRecord(member, found, audit.ActionMeetingChanged)
	if err != nil {
		return Meeting{}, err
	}
	update, err := updateOf(record, found, changes)
	if err != nil {
		return Meeting{}, err
	}
	if len(update.Record.ChangedFields) == 0 {
		return presented(found)
	}
	changed, err := s.Store.UpdateMeeting(ctx, update)
	if err != nil {
		return Meeting{}, fmt.Errorf("update meeting: %w", err)
	}
	return presented(changed)
}

func updateOf(record audit.Record, found Meeting, changes Changes) (MeetingUpdate, error) {
	update := MeetingUpdate{
		Organization: found.Organization, ID: found.ID, Title: found.Title, Agenda: found.Agenda, ScheduledAt: found.ScheduledAt,
		Record: record,
	}
	if changes.Title != nil {
		title, err := parseTitle(*changes.Title)
		if err != nil {
			return MeetingUpdate{}, err
		}
		if title != found.Title {
			update.Title = title
			update.Record.ChangedFields = append(update.Record.ChangedFields, fieldTitle)
		}
	}
	if changes.Agenda != nil {
		agenda, err := parseAgenda(*changes.Agenda)
		if err != nil {
			return MeetingUpdate{}, err
		}
		if agenda != found.Agenda {
			update.Agenda = agenda
			update.Record.ChangedFields = append(update.Record.ChangedFields, fieldAgenda)
		}
	}
	if changes.Schedule != nil && !sameInstant(changes.Schedule.At, found.ScheduledAt) {
		update.ScheduledAt = inUTC(changes.Schedule.At)
		update.Record.ChangedFields = append(update.Record.ChangedFields, fieldScheduledAt)
	}
	return update, nil
}

func sameInstant(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// Cancel cancels a Scheduled meeting of Organization id and records who cancelled it and when, with no
// meeting content. The meeting stays readable. It returns the same errors as Edit that concern access
// and cancellation, and ErrMeetingNotScheduled once recording started.
func (s *Service) Cancel(ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string) (Meeting, error) {
	found, err := s.changeable(ctx, member, id, rawMeeting, ActionCancel)
	if err != nil {
		return Meeting{}, err
	}
	if found.Status != StatusScheduled {
		return Meeting{}, ErrMeetingNotScheduled
	}
	record, err := s.meetingRecord(member, found, audit.ActionMeetingCancelled)
	if err != nil {
		return Meeting{}, err
	}
	cancelled, err := s.Store.CancelMeeting(ctx, MeetingCancellation{Organization: found.Organization, ID: found.ID, Record: record})
	if err != nil {
		return Meeting{}, fmt.Errorf("cancel meeting: %w", err)
	}
	return presented(cancelled)
}

func (s *Service) changeable(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, action Action,
) (Meeting, error) {
	actor, found, err := s.readableMeeting(ctx, member, id, rawMeeting)
	if err != nil {
		return Meeting{}, err
	}
	if !Allows(actor, AccessRequest{Action: action, Department: found.Department, Organizer: found.Organizer}) {
		return Meeting{}, ErrAccessDenied
	}
	if found.Status == StatusCancelled {
		return Meeting{}, ErrMeetingCancelled
	}
	return found, nil
}

func (s *Service) meetingRecord(member organizations.Member, meeting Meeting, action audit.Action) (audit.Record, error) {
	recordID, err := s.newID()
	if err != nil {
		return audit.Record{}, err
	}
	return audit.Record{
		ID: string(recordID), Actor: member.User, Action: action, OrganizationID: string(meeting.Organization),
		OccurredAt: s.Clock.Now(), MeetingID: string(meeting.ID),
	}, nil
}

package meetings

import (
	"context"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// MeetingUpdate is the new title, agenda, scheduled time (in UTC), and Confidential flag of a Scheduled,
// Recording, or Paused meeting, with the Audit Record the store keeps once recording has started.
type MeetingUpdate struct {
	Organization organizations.ID
	ID           MeetingID
	Title        string
	Agenda       string
	ScheduledAt  *time.Time
	Confidential bool
	Record       audit.Record
}

// MeetingCancellation cancels a Scheduled meeting, with the Audit Record of the cancellation.
type MeetingCancellation struct {
	Organization organizations.ID
	ID           MeetingID
	Record       audit.Record
}

// Edit changes the title, agenda, scheduled time, and Confidential flag of a Scheduled or Recording
// meeting of Organization id. An edit while the meeting is Scheduled leaves no Audit Record; once
// recording has started, each edit leaves one that names the changed fields, never their values. An
// edit that changes nothing stores nothing. It returns ErrMeetingNotFound for a meeting member may not
// read, ErrEditDenied for one member may read but not edit, ErrMeetingCancelled once it was cancelled,
// ErrInvalidTitle, or ErrInvalidAgenda.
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
		Confidential: found.Confidential, Record: record,
	}
	if err := update.applyText(found, changes); err != nil {
		return MeetingUpdate{}, err
	}
	update.applySettings(found, changes)
	return update, nil
}

func (u *MeetingUpdate) applyText(found Meeting, changes Changes) error {
	if changes.Title != nil {
		title, err := parseTitle(*changes.Title)
		if err != nil {
			return err
		}
		if title != found.Title {
			u.Title = title
			u.Record.ChangedFields = append(u.Record.ChangedFields, fieldTitle)
		}
	}
	if changes.Agenda != nil {
		agenda, err := parseAgenda(*changes.Agenda)
		if err != nil {
			return err
		}
		if agenda != found.Agenda {
			u.Agenda = agenda
			u.Record.ChangedFields = append(u.Record.ChangedFields, fieldAgenda)
		}
	}
	return nil
}

func (u *MeetingUpdate) applySettings(found Meeting, changes Changes) {
	if changes.Schedule != nil && !sameInstant(changes.Schedule.At, found.ScheduledAt) {
		u.ScheduledAt = inUTC(changes.Schedule.At)
		u.Record.ChangedFields = append(u.Record.ChangedFields, fieldScheduledAt)
	}
	if changes.Confidential != nil && *changes.Confidential != found.Confidential {
		u.Confidential = *changes.Confidential
		u.Record.ChangedFields = append(u.Record.ChangedFields, fieldConfidential)
	}
}

func sameInstant(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// Cancel cancels a Scheduled meeting of Organization id and records who cancelled it and when, with no
// meeting content. The meeting stays readable. It returns ErrMeetingNotFound for a meeting member may
// not read, ErrCancelDenied for one member may read but not cancel, ErrMeetingCancelled once it was
// cancelled, and ErrMeetingNotScheduled once recording started.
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
	if err := authorize(actor, found, action); err != nil {
		return Meeting{}, err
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

package meetings_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func storedMeeting(organizer directory.MembershipID) (*fakeStore, meetings.Meeting) {
	scheduled := time.Date(2026, 12, 10, 12, 30, 0, 0, time.UTC)
	stored := meetings.Meeting{
		ID: meetings.MeetingID(uuid.NewString()), Organization: organization, Department: department,
		Organizer: organizer, Title: "Planning", ScheduledAt: &scheduled, Status: meetings.StatusScheduled,
		TimeZone: "America/Sao_Paulo",
	}
	return &fakeStore{stored: map[meetings.MeetingID]meetings.Meeting{stored.ID: stored}}, stored
}

func TestComponentAReaderSeesTheMeetingInTheOrganizationTimeZone(t *testing.T) {
	store, stored := storedMeeting("organizer")

	read, err := newService(collaborator(), store).Read(context.Background(), actingMember(), organization, string(stored.ID))

	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if read.ScheduledAt == nil || read.ScheduledAt.Hour() != 9 || read.ScheduledAt.Minute() != 30 || read.Title != "Planning" {
		t.Fatalf("read %+v, want 09:30 in America/Sao_Paulo", read)
	}
}

func TestComponentAMeetingTheActorCannotReadLooksLikeOneThatDoesNotExist(t *testing.T) {
	store, stored := storedMeeting("organizer")
	elsewhere := fakeActors{actor: meetings.Actor{Membership: "x",
		Departments: map[organizations.DepartmentID]directory.Role{"other": directory.RoleDepartmentManager}}}
	cases := map[string]struct {
		actors fakeActors
		id     string
	}{
		"not in the Department": {elsewhere, string(stored.ID)},
		"does not exist":        {collaborator(), uuid.NewString()},
		"not an identifier":     {collaborator(), "../etc/passwd"},
	}
	for name, c := range cases {
		_, err := newService(c.actors, store).Read(context.Background(), actingMember(), organization, c.id)
		if !errors.Is(err, meetings.ErrMeetingNotFound) {
			t.Errorf("%s: error %v, want ErrMeetingNotFound", name, err)
		}
	}
}

func TestComponentTheOrganizerReadsTheirMeetingAfterLeavingTheDepartment(t *testing.T) {
	store, stored := storedMeeting("organizer")
	organizer := fakeActors{actor: meetings.Actor{Membership: "organizer"}}

	if _, err := newService(organizer, store).Read(context.Background(), actingMember(), organization, string(stored.ID)); err != nil {
		t.Fatalf("the Meeting Organizer must read: %v", err)
	}
}

func TestComponentReadingChecksTheOrganizationAndReportsFailures(t *testing.T) {
	store, stored := storedMeeting("organizer")
	id := string(stored.ID)
	cases := map[string]struct {
		service *meetings.Service
		member  organizations.Member
		target  organizations.ID
		want    error
	}{
		"no active organization": {newService(collaborator(), store), organizations.Member{User: actingMember().User}, organization, organizations.ErrActiveOrganizationRequired},
		"another organization":   {newService(collaborator(), store), actingMember(), organizations.ID(uuid.NewString()), organizations.ErrNotFound},
		"actor failure":          {newService(fakeActors{err: errors.New("down")}, store), actingMember(), organization, nil},
		"store failure":          {newService(collaborator(), &fakeStore{err: errors.New("down")}), actingMember(), organization, nil},
	}
	for name, c := range cases {
		_, err := c.service.Read(context.Background(), c.member, c.target, id)
		if err == nil || c.want != nil && !errors.Is(err, c.want) || errors.Is(err, meetings.ErrMeetingNotFound) {
			t.Errorf("%s: error %v", name, err)
		}
	}
}

func TestComponentAConfidentialMeetingLooksLikeOneThatDoesNotExistToAnyoneOutsideItsReaders(t *testing.T) {
	store, stored := storedMeeting("organizer")
	stored.Confidential = true
	store.stored[stored.ID] = stored
	cases := map[string]struct {
		actor meetings.Actor
		want  error
	}{
		"collaborator of the Department": {collaborator().actor, meetings.ErrMeetingNotFound},
		"department reader": {meetings.Actor{Membership: "x",
			Departments: map[organizations.DepartmentID]directory.Role{department: directory.RoleDepartmentReader}}, meetings.ErrMeetingNotFound},
		"auditor": {meetings.Actor{Membership: "x", OrganizationAuditor: true}, meetings.ErrMeetingNotFound},
		"department manager": {meetings.Actor{Membership: "x",
			Departments: map[organizations.DepartmentID]directory.Role{department: directory.RoleDepartmentManager}}, nil},
		"organizer": {meetings.Actor{Membership: "organizer"}, nil},
	}
	for name, c := range cases {
		_, err := newService(fakeActors{actor: c.actor}, store).Read(context.Background(), actingMember(), organization, string(stored.ID))
		if !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
}

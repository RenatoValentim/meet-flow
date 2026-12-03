package meetings_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func organizerActors() fakeActors {
	return fakeActors{actor: meetings.Actor{Membership: "organizer"}}
}

func TestComponentTheOrganizerAddsAnInternalParticipantByMembership(t *testing.T) {
	store, stored := storedMeeting("organizer")
	membership := uuid.NewString()

	added, err := newService(organizerActors(), store).AddParticipant(context.Background(), actingMember(), organization,
		string(stored.ID), meetings.ParticipantInput{Membership: membership})

	if err != nil || added.Membership != directory.MembershipID(membership) || added.Name != "" {
		t.Fatalf("added %+v, error %v", added, err)
	}
	if len(store.participants[stored.ID]) != 1 {
		t.Fatalf("stored %+v", store.participants)
	}
}

func TestComponentTheOrganizerAddsAnExternalParticipantWithANameAndAnOptionalRole(t *testing.T) {
	store, stored := storedMeeting("organizer")
	service := newService(organizerActors(), store)

	named, err := service.AddParticipant(context.Background(), actingMember(), organization, string(stored.ID),
		meetings.ParticipantInput{Name: "  Ana Souza ", Role: " Auditora externa "})
	bare, bareErr := service.AddParticipant(context.Background(), actingMember(), organization, string(stored.ID),
		meetings.ParticipantInput{Name: "Bruno"})

	if err != nil || named.Name != "Ana Souza" || named.Role != "Auditora externa" || named.Membership != "" {
		t.Fatalf("named %+v, error %v", named, err)
	}
	if bareErr != nil || bare.Name != "Bruno" || bare.Role != "" {
		t.Fatalf("bare %+v, error %v", bare, bareErr)
	}
}

func TestComponentAParticipantThatBreaksARuleOrALimitIsRefused(t *testing.T) {
	cases := map[string]struct {
		input meetings.ParticipantInput
		want  error
	}{
		"nothing":            {meetings.ParticipantInput{}, meetings.ErrInvalidParticipant},
		"blank name":         {meetings.ParticipantInput{Name: "  "}, meetings.ErrInvalidParticipant},
		"name of 201":        {meetings.ParticipantInput{Name: strings.Repeat("é", 201)}, meetings.ErrInvalidParticipant},
		"role of 201":        {meetings.ParticipantInput{Name: "Ana", Role: strings.Repeat("é", 201)}, meetings.ErrInvalidParticipant},
		"both kinds at once": {meetings.ParticipantInput{Name: "Ana", Membership: uuid.NewString()}, meetings.ErrInvalidParticipant},
		"role on internal":   {meetings.ParticipantInput{Role: "x", Membership: uuid.NewString()}, meetings.ErrInvalidParticipant},
		"not an identifier":  {meetings.ParticipantInput{Membership: "../etc/passwd"}, meetings.ErrParticipantNotFound},
	}
	for name, c := range cases {
		store, stored := storedMeeting("organizer")
		_, err := newService(organizerActors(), store).AddParticipant(context.Background(), actingMember(), organization,
			string(stored.ID), c.input)
		if !errors.Is(err, c.want) || len(store.participants[stored.ID]) != 0 {
			t.Errorf("%s: error %v, stored %d", name, err, len(store.participants[stored.ID]))
		}
	}
}

func TestComponentTheLimitsOnAParticipantAreInclusive(t *testing.T) {
	store, stored := storedMeeting("organizer")

	_, err := newService(organizerActors(), store).AddParticipant(context.Background(), actingMember(), organization,
		string(stored.ID), meetings.ParticipantInput{Name: strings.Repeat("é", 200), Role: strings.Repeat("é", 200)})

	if err != nil {
		t.Fatalf("a name and a role of 200 characters must be accepted: %v", err)
	}
}

func TestComponentOnlyTheOrganizerChangesParticipantsAndOthersLearnNothingAboutUnreadableMeetings(t *testing.T) {
	store, stored := storedMeeting("organizer")
	input := meetings.ParticipantInput{Name: "Ana"}
	cases := map[string]struct {
		actors fakeActors
		want   error
	}{
		"department collaborator": {collaborator(), meetings.ErrAccessDenied},
		"stranger":                {fakeActors{actor: meetings.Actor{Membership: "x"}}, meetings.ErrMeetingNotFound},
	}
	for name, c := range cases {
		_, err := newService(c.actors, store).AddParticipant(context.Background(), actingMember(), organization, string(stored.ID), input)
		if !errors.Is(err, c.want) || len(store.participants[stored.ID]) != 0 {
			t.Errorf("%s: error %v", name, err)
		}
	}
}

func TestComponentAnInternalParticipantOfAnotherDepartmentReadsTheMeetingAndItsParticipants(t *testing.T) {
	store, stored := storedMeeting("organizer")
	store.participants = map[meetings.MeetingID][]meetings.Participant{
		stored.ID: {{Membership: "guest"}, {Name: "Ana", Role: "Visitante"}},
	}
	service := newService(fakeActors{actor: meetings.Actor{Membership: "guest"}}, store)

	read, readErr := service.Read(context.Background(), actingMember(), organization, string(stored.ID))
	listed, listErr := service.Participants(context.Background(), actingMember(), organization, string(stored.ID))

	if readErr != nil || read.ID != stored.ID {
		t.Fatalf("read %+v, error %v", read, readErr)
	}
	if listErr != nil || len(listed) != 2 {
		t.Fatalf("listed %+v, error %v", listed, listErr)
	}
}

func TestComponentParticipantsOfAnUnreadableMeetingCannotBeListed(t *testing.T) {
	store, stored := storedMeeting("organizer")
	store.participants = map[meetings.MeetingID][]meetings.Participant{stored.ID: {{Name: "Ana"}}}
	stranger := fakeActors{actor: meetings.Actor{Membership: "stranger"}}

	_, err := newService(stranger, store).Participants(context.Background(), actingMember(), organization, string(stored.ID))
	_, missing := newService(stranger, store).Participants(context.Background(), actingMember(), organization, uuid.NewString())

	if !errors.Is(err, meetings.ErrMeetingNotFound) || !errors.Is(missing, meetings.ErrMeetingNotFound) {
		t.Fatalf("errors %v and %v, want ErrMeetingNotFound for both", err, missing)
	}
}

func TestComponentParticipantFailuresAreReportedAndTheOrganizationIsChecked(t *testing.T) {
	store, stored := storedMeeting("organizer")
	id := string(stored.ID)
	input := meetings.ParticipantInput{Name: "Ana"}
	cases := map[string]struct {
		service *meetings.Service
		member  organizations.Member
		target  organizations.ID
		want    error
	}{
		"no active organization": {newService(organizerActors(), store), organizations.Member{User: actingMember().User}, organization, organizations.ErrActiveOrganizationRequired},
		"another organization":   {newService(organizerActors(), store), actingMember(), organizations.ID(uuid.NewString()), organizations.ErrNotFound},
		"store failure":          {newService(organizerActors(), &fakeStore{err: errors.New("down")}), actingMember(), organization, nil},
	}
	for name, c := range cases {
		_, addErr := c.service.AddParticipant(context.Background(), c.member, c.target, id, input)
		_, listErr := c.service.Participants(context.Background(), c.member, c.target, id)
		for _, err := range []error{addErr, listErr} {
			if err == nil || c.want != nil && !errors.Is(err, c.want) || errors.Is(err, meetings.ErrMeetingNotFound) {
				t.Errorf("%s: error %v", name, err)
			}
		}
	}
}

func TestComponentTheStoreRefusalsOfAParticipantReachTheCaller(t *testing.T) {
	for _, want := range []error{meetings.ErrParticipantNotFound, meetings.ErrTooManyParticipants} {
		store, stored := storedMeeting("organizer")
		store.participantErr = want

		_, err := newService(organizerActors(), store).AddParticipant(context.Background(), actingMember(), organization,
			string(stored.ID), meetings.ParticipantInput{Membership: uuid.NewString()})

		if !errors.Is(err, want) {
			t.Errorf("error %v, want %v", err, want)
		}
	}
}

func TestComponentEveryParticipantAddedLeavesAnAuditRecordNamingTheFieldAndNeverTheContent(t *testing.T) {
	store, stored := storedMeeting("organizer")

	_, err := newService(organizerActors(), store).AddParticipant(context.Background(), actingMember(), organization,
		string(stored.ID), meetings.ParticipantInput{Name: "Ana Souza", Role: "Auditora"})

	if err != nil || len(store.changes) != 1 {
		t.Fatalf("error %v, changes %+v", err, store.changes)
	}
	change := store.changes[0]
	if change.MeetingID != string(stored.ID) || change.Action != audit.ActionMeetingChanged ||
		change.OrganizationID != string(organization) || change.Actor != actingMember().User ||
		!change.OccurredAt.Equal(now()) || len(change.ChangedFields) != 1 || change.ChangedFields[0] != "participants" || change.ID == "" {
		t.Fatalf("change %+v", change)
	}
	if text := fmt.Sprintf("%+v", change); strings.Contains(text, "Ana") || strings.Contains(text, "Auditora") {
		t.Fatalf("the Audit Record carries content: %s", text)
	}
}

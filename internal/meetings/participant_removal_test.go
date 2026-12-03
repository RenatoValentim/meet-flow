package meetings_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func withParticipants(store *fakeStore, id meetings.MeetingID) (meetings.Participant, meetings.Participant) {
	ana := meetings.Participant{ID: meetings.ParticipantID(uuid.NewString()), Name: "Ana Souza"}
	bruno := meetings.Participant{ID: meetings.ParticipantID(uuid.NewString()), Name: "Bruno"}
	store.participants = map[meetings.MeetingID][]meetings.Participant{id: {ana, bruno}}
	return ana, bruno
}

func TestComponentTheOrganizerAndTheDepartmentManagersRemoveAParticipant(t *testing.T) {
	for name, actors := range map[string]fakeActors{"organizer": organizerActors(), "manager": manager()} {
		store, stored := storedMeeting("organizer")
		ana, bruno := withParticipants(store, stored.ID)

		err := newService(actors, store).RemoveParticipant(context.Background(), actingMember(), organization,
			string(stored.ID), string(ana.ID))

		if err != nil || len(store.participants[stored.ID]) != 1 || store.participants[stored.ID][0].ID != bruno.ID {
			t.Errorf("%s: error %v, left %+v", name, err, store.participants[stored.ID])
		}
	}
}

func TestComponentRemovingAParticipantLeavesAnAuditRecordNamingTheFieldAndNeverTheContent(t *testing.T) {
	store, stored := storedMeeting("organizer")
	ana, _ := withParticipants(store, stored.ID)

	err := newService(organizerActors(), store).RemoveParticipant(context.Background(), actingMember(), organization,
		string(stored.ID), string(ana.ID))

	if err != nil || len(store.changes) != 1 {
		t.Fatalf("error %v, changes %+v", err, store.changes)
	}
	change := store.changes[0]
	if change.MeetingID != string(stored.ID) || change.Action != audit.ActionMeetingChanged || change.Actor != actingMember().User ||
		!change.OccurredAt.Equal(now()) || strings.Join(audit.FieldNames(change.ChangedFields), ",") != "participants" {
		t.Fatalf("change %+v", change)
	}
	if text := fmt.Sprintf("%+v", change); strings.Contains(text, "Ana") {
		t.Fatalf("the Audit Record carries content: %s", text)
	}
}

func TestComponentOthersCannotRemoveAParticipantAndUnreadableMeetingsStayHidden(t *testing.T) {
	cases := map[string]struct {
		actors fakeActors
		want   error
	}{
		"department collaborator": {collaborator(), meetings.ErrParticipantsDenied},
		"organizer who left":      {fakeActors{actor: meetings.Actor{Membership: "organizer"}}, meetings.ErrParticipantsDenied},
		"stranger":                {fakeActors{actor: meetings.Actor{Membership: "x"}}, meetings.ErrMeetingNotFound},
	}
	for name, c := range cases {
		store, stored := storedMeeting("organizer")
		ana, _ := withParticipants(store, stored.ID)

		err := newService(c.actors, store).RemoveParticipant(context.Background(), actingMember(), organization,
			string(stored.ID), string(ana.ID))

		if !errors.Is(err, c.want) || len(store.participants[stored.ID]) != 2 {
			t.Errorf("%s: error %v, left %d", name, err, len(store.participants[stored.ID]))
		}
	}
}

func TestComponentACancelledMeetingKeepsItsParticipants(t *testing.T) {
	store, stored := storedMeeting("organizer")
	ana, _ := withParticipants(store, stored.ID)
	stored.Status = meetings.StatusCancelled
	store.stored[stored.ID] = stored

	err := newService(manager(), store).RemoveParticipant(context.Background(), actingMember(), organization,
		string(stored.ID), string(ana.ID))

	if !errors.Is(err, meetings.ErrMeetingCancelled) || len(store.participants[stored.ID]) != 2 {
		t.Fatalf("error %v, left %d", err, len(store.participants[stored.ID]))
	}
}

func TestComponentAnIdentifierThatIsNoParticipantOfTheMeetingCannotBeRemoved(t *testing.T) {
	for name, raw := range map[string]string{"another participant": uuid.NewString(), "not an identifier": "not-an-id"} {
		store, stored := storedMeeting("organizer")
		withParticipants(store, stored.ID)

		err := newService(manager(), store).RemoveParticipant(context.Background(), actingMember(), organization, string(stored.ID), raw)

		if !errors.Is(err, meetings.ErrParticipantNotListed) || len(store.participants[stored.ID]) != 2 {
			t.Errorf("%s: error %v", name, err)
		}
	}
}

func TestComponentTheStoreRefusalToRemoveAParticipantMarkedPresentReachesTheCaller(t *testing.T) {
	store, stored := storedMeeting("organizer")
	ana, _ := withParticipants(store, stored.ID)
	store.participantErr = meetings.ErrParticipantRecorded

	err := newService(manager(), store).RemoveParticipant(context.Background(), actingMember(), organization,
		string(stored.ID), string(ana.ID))

	if !errors.Is(err, meetings.ErrParticipantRecorded) {
		t.Fatalf("error %v", err)
	}
}

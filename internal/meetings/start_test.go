package meetings_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func organizerIn(role directory.Role) fakeActors {
	actor := meetings.Actor{Membership: "organizer"}
	if role != "" {
		actor.Departments = map[organizations.DepartmentID]directory.Role{department: role}
	}
	return fakeActors{actor: actor}
}

func manyIDs(count int) []string {
	ids := make([]string, count)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	return ids
}

func TestComponentTheOrganizerStartsRecordingByConfirmingTheNoticeAndMarkingWhoIsPresent(t *testing.T) {
	store, stored := storedMeeting("organizer")
	notice, present := uuid.NewString(), []string{uuid.NewString(), uuid.NewString()}

	confirmed, err := newService(organizerIn(directory.RoleCollaborator), store).Start(context.Background(), actingMember(),
		organization, string(stored.ID), meetings.StartInput{Notice: notice, Present: present})

	if err != nil || confirmed.NoticeID != meetings.NoticeID(notice) || confirmed.NoticeVersion != 3 || confirmed.Meeting != stored.ID {
		t.Fatalf("confirmed %+v, error %v", confirmed, err)
	}
	if len(store.started) != 1 {
		t.Fatalf("started %+v", store.started)
	}
	got := store.started[0]
	if got.Meeting != stored.ID || got.Organization != organization || got.Membership != "organizer" || got.Notice != meetings.NoticeID(notice) ||
		!got.ConfirmedAt.Equal(now()) || joinParticipants(got.Present) != strings.Join(present, ",") || got.ID == "" {
		t.Fatalf("recording %+v", got)
	}
}

func TestComponentStartingRecordingCarriesAnAuditRecordWithIdentifiersOnly(t *testing.T) {
	store, stored := storedMeeting("organizer")

	_, err := newService(organizerIn(directory.RoleCollaborator), store).Start(context.Background(), actingMember(),
		organization, string(stored.ID), meetings.StartInput{Notice: uuid.NewString(), Present: []string{uuid.NewString()}})

	if err != nil || len(store.started) != 1 {
		t.Fatalf("error %v, started %+v", err, store.started)
	}
	record := store.started[0].Record
	if record.Action != audit.ActionRecordingStarted || record.Actor != actingMember().User || !record.OccurredAt.Equal(now()) ||
		record.MeetingID != string(stored.ID) || record.OrganizationID != string(organization) || record.ID == "" ||
		len(record.ChangedFields) != 0 || record.ID == store.started[0].ID {
		t.Fatalf("record %+v", record)
	}
}

func TestComponentRecordingDoesNotStartUnlessTheRightPersonConfirmsTheNoticeOnAScheduledMeeting(t *testing.T) {
	notice := uuid.NewString()
	manager := fakeActors{actor: meetings.Actor{Membership: "manager",
		Departments: map[organizations.DepartmentID]directory.Role{department: directory.RoleDepartmentManager}}}
	collaboratorOrganizer := organizerIn(directory.RoleCollaborator)
	withNotice := meetings.StartInput{Notice: notice}
	cases := map[string]struct {
		actors fakeActors
		status meetings.Status
		input  meetings.StartInput
		want   error
	}{
		"another manager of the Department":  {manager, meetings.StatusScheduled, withNotice, meetings.ErrStartDenied},
		"a stranger":                         {fakeActors{actor: meetings.Actor{Membership: "x"}}, meetings.StatusScheduled, withNotice, meetings.ErrMeetingNotFound},
		"an organizer without an assignment": {organizerIn(""), meetings.StatusScheduled, withNotice, meetings.ErrStartDenied},
		"an organizer who only reads":        {organizerIn(directory.RoleDepartmentReader), meetings.StatusScheduled, withNotice, meetings.ErrStartDenied},
		"a meeting already recording":        {collaboratorOrganizer, meetings.StatusRecording, withNotice, meetings.ErrMeetingNotScheduled},
		"no confirmation":                    {collaboratorOrganizer, meetings.StatusScheduled, meetings.StartInput{}, meetings.ErrNoticeNotConfirmed},
		"a present person that is no id": {collaboratorOrganizer, meetings.StatusScheduled,
			meetings.StartInput{Notice: notice, Present: []string{"../x"}}, meetings.ErrPresentUnknown},
		"too many present": {collaboratorOrganizer, meetings.StatusScheduled,
			meetings.StartInput{Notice: notice, Present: manyIDs(meetings.MaxParticipants + 1)}, meetings.ErrTooManyPresent},
		"a notice id that is not canonical": {collaboratorOrganizer, meetings.StatusScheduled,
			meetings.StartInput{Notice: strings.ToUpper(notice)}, meetings.ErrNoticeNotConfirmed},
		"the limit of present people with an unknown one": {collaboratorOrganizer, meetings.StatusScheduled,
			meetings.StartInput{Notice: notice, Present: append(manyIDs(meetings.MaxParticipants-1), "../x")}, meetings.ErrPresentUnknown},
	}
	for name, c := range cases {
		store, stored := storedMeeting("organizer")
		stored.Status = c.status
		store.stored[stored.ID] = stored

		_, err := newService(c.actors, store).Start(context.Background(), actingMember(), organization, string(stored.ID), c.input)

		if !errors.Is(err, c.want) || len(store.started) != 0 {
			t.Errorf("%s: error %v, started %d", name, err, len(store.started))
		}
	}
}

func TestComponentTheStoreRefusalsOfAStartReachTheCaller(t *testing.T) {
	refusals := []error{meetings.ErrNoticeNotFound, meetings.ErrNoticeSuperseded, meetings.ErrMeetingNotScheduled, meetings.ErrPresentUnknown}
	for _, want := range refusals {
		store, stored := storedMeeting("organizer")
		store.startErr = want

		_, err := newService(organizerIn(directory.RoleCollaborator), store).Start(context.Background(), actingMember(),
			organization, string(stored.ID), meetings.StartInput{Notice: uuid.NewString()})

		if !errors.Is(err, want) {
			t.Errorf("error %v, want %v", err, want)
		}
	}
}

func TestComponentTheStartChecksTheOrganizationAndHidesUnreadableMeetings(t *testing.T) {
	store, stored := storedMeeting("organizer")
	input := meetings.StartInput{Notice: uuid.NewString()}
	service := newService(organizerIn(directory.RoleCollaborator), store)

	_, noOrganization := service.Start(context.Background(), organizations.Member{User: actingMember().User}, organization, string(stored.ID), input)
	_, elsewhere := service.Start(context.Background(), actingMember(), organizations.ID(uuid.NewString()), string(stored.ID), input)
	_, missing := service.Start(context.Background(), actingMember(), organization, uuid.NewString(), input)

	if !errors.Is(noOrganization, organizations.ErrActiveOrganizationRequired) || !errors.Is(elsewhere, organizations.ErrNotFound) ||
		!errors.Is(missing, meetings.ErrMeetingNotFound) || len(store.started) != 0 {
		t.Fatalf("errors %v, %v, %v", noOrganization, elsewhere, missing)
	}
}

func TestComponentAMeetingInRecordingStillAcceptsEditsByTheOrganizerAndManagersWithAMeetingChangedRecord(t *testing.T) {
	for name, actors := range map[string]fakeActors{"organizer": organizerIn(directory.RoleCollaborator), "manager": manager()} {
		store, stored := storedMeeting("organizer")
		stored.Status = meetings.StatusRecording
		store.stored[stored.ID] = stored

		edited, err := newService(actors, store).Edit(context.Background(), actingMember(), organization, string(stored.ID),
			meetings.Changes{Title: text("Retro")})

		if err != nil || edited.Title != "Retro" || len(store.updates) != 1 || store.updates[0].Record.Action != audit.ActionMeetingChanged {
			t.Errorf("%s: edited %+v, error %v, updates %+v", name, edited, err, store.updates)
		}
	}
}

func TestComponentAMeetingInRecordingCannotBeCancelledAndACancelledOneTakesNoParticipants(t *testing.T) {
	store, stored := storedMeeting("organizer")
	stored.Status = meetings.StatusRecording
	store.stored[stored.ID] = stored

	_, cancelErr := newService(organizerIn(directory.RoleCollaborator), store).Cancel(context.Background(), actingMember(), organization, string(stored.ID))

	stored.Status = meetings.StatusCancelled
	store.stored[stored.ID] = stored
	_, addErr := newService(organizerActors(), store).AddParticipant(context.Background(), actingMember(), organization,
		string(stored.ID), meetings.ParticipantInput{Name: "Ana"})

	if !errors.Is(cancelErr, meetings.ErrMeetingNotScheduled) || len(store.cancellations) != 0 ||
		!errors.Is(addErr, meetings.ErrMeetingCancelled) || len(store.participants[stored.ID]) != 0 {
		t.Fatalf("cancel error %v, add error %v", cancelErr, addErr)
	}
}

func joinParticipants(ids []meetings.ParticipantID) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = string(id)
	}
	return strings.Join(names, ",")
}

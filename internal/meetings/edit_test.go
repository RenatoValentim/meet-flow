package meetings_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func manager() fakeActors {
	return fakeActors{actor: meetings.Actor{
		Membership:  "manager",
		Departments: map[organizations.DepartmentID]directory.Role{department: directory.RoleDepartmentManager},
	}}
}

func text(value string) *string { return &value }

func TestComponentAManagerEditsTitleAgendaAndScheduledTime(t *testing.T) {
	store, stored := storedMeeting("organizer")
	moved := time.Date(2026, 12, 11, 15, 0, 0, 0, time.FixedZone("-03", -3*60*60))

	edited, err := newService(manager(), store).Edit(context.Background(), actingMember(), organization, string(stored.ID),
		meetings.Changes{Title: text("  Retro "), Agenda: text("Wins"), Schedule: &meetings.Schedule{At: &moved}})

	if err != nil {
		t.Fatalf("edit: %v", err)
	}
	if edited.Title != "Retro" || edited.Agenda != "Wins" || edited.ScheduledAt == nil || !edited.ScheduledAt.Equal(moved) ||
		edited.ScheduledAt.Hour() != 15 {
		t.Fatalf("edited %+v", edited)
	}
	update := store.updates[0]
	if update.ScheduledAt.Location() != time.UTC || update.Title != "Retro" {
		t.Fatalf("stored update %+v", update)
	}
}

func TestComponentAnEditLeavesUntouchedFieldsAndCanClearTheTime(t *testing.T) {
	store, stored := storedMeeting("organizer")

	edited, err := newService(manager(), store).Edit(context.Background(), actingMember(), organization, string(stored.ID),
		meetings.Changes{Schedule: &meetings.Schedule{}})

	if err != nil || edited.ScheduledAt != nil || edited.Title != "Planning" {
		t.Fatalf("edited %+v, error %v", edited, err)
	}
}

func TestComponentTheOrganizerWhoLeftTheDepartmentCanReadButNoLongerChangeTheMeeting(t *testing.T) {
	store, stored := storedMeeting("organizer")
	actors := fakeActors{actor: meetings.Actor{Membership: "organizer"}}
	service := newService(actors, store)

	_, editErr := service.Edit(context.Background(), actingMember(), organization, string(stored.ID), meetings.Changes{Title: text("New")})
	_, cancelErr := service.Cancel(context.Background(), actingMember(), organization, string(stored.ID))
	_, readErr := service.Read(context.Background(), actingMember(), organization, string(stored.ID))

	if !errors.Is(editErr, meetings.ErrEditDenied) || !errors.Is(cancelErr, meetings.ErrCancelDenied) || readErr != nil ||
		len(store.updates) != 0 || len(store.cancellations) != 0 {
		t.Fatalf("errors %v, %v, %v", editErr, cancelErr, readErr)
	}
}

func TestComponentAnEditRecordsTheActorTimeAndChangedFieldNamesButNoContent(t *testing.T) {
	store, stored := storedMeeting("organizer")

	_, err := newService(manager(), store).Edit(context.Background(), actingMember(), organization, string(stored.ID),
		meetings.Changes{Title: text("Secret merger"), Agenda: text("Secret agenda")})

	if err != nil {
		t.Fatalf("edit: %v", err)
	}
	record := store.updates[0].Record
	if record.Action != audit.ActionMeetingChanged || record.Actor != actingMember().User || record.OccurredAt != now() ||
		record.MeetingID != string(stored.ID) || record.OrganizationID != string(organization) ||
		strings.Join(audit.FieldNames(record.ChangedFields), ",") != "title,agenda" {
		t.Fatalf("record %+v", record)
	}
	if strings.Contains(strings.Join(audit.FieldNames(record.ChangedFields), ""), "Secret") {
		t.Fatal("the Audit Record must not carry meeting content")
	}
}

func TestComponentAnEditChangesTheConfidentialFlagAndRecordsOnlyItsName(t *testing.T) {
	store, stored := storedMeeting("organizer")
	confidential := true

	edited, err := newService(manager(), store).Edit(context.Background(), actingMember(), organization, string(stored.ID),
		meetings.Changes{Confidential: &confidential})

	if err != nil || !edited.Confidential || len(store.updates) != 1 || !store.updates[0].Confidential ||
		strings.Join(audit.FieldNames(store.updates[0].Record.ChangedFields), ",") != "confidential" {
		t.Fatalf("edited %+v, error %v, updates %+v", edited, err, store.updates)
	}
}

func TestComponentAnEditThatRepeatsTheConfidentialFlagStoresNothing(t *testing.T) {
	store, stored := storedMeeting("organizer")
	same := stored.Confidential

	_, err := newService(manager(), store).Edit(context.Background(), actingMember(), organization, string(stored.ID),
		meetings.Changes{Confidential: &same})

	if err != nil || len(store.updates) != 0 {
		t.Fatalf("error %v, updates %d", err, len(store.updates))
	}
}

func TestComponentAnEditThatChangesNothingStoresNothing(t *testing.T) {
	store, stored := storedMeeting("organizer")

	edited, err := newService(manager(), store).Edit(context.Background(), actingMember(), organization, string(stored.ID),
		meetings.Changes{Title: text("Planning")})

	if err != nil || edited.Title != "Planning" || len(store.updates) != 0 {
		t.Fatalf("edited %+v, error %v, updates %d", edited, err, len(store.updates))
	}
}

func TestComponentAnEditThatBreaksALimitIsRefused(t *testing.T) {
	cases := map[string]struct {
		changes meetings.Changes
		want    error
	}{
		"empty title": {meetings.Changes{Title: text("  ")}, meetings.ErrInvalidTitle},
		"long agenda": {meetings.Changes{Agenda: text(strings.Repeat("a", 10001))}, meetings.ErrInvalidAgenda},
	}
	for name, c := range cases {
		store, stored := storedMeeting("organizer")
		_, err := newService(manager(), store).Edit(context.Background(), actingMember(), organization, string(stored.ID), c.changes)
		if !errors.Is(err, c.want) || len(store.updates) != 0 {
			t.Errorf("%s: error %v, updates %d", name, err, len(store.updates))
		}
	}
}

func TestComponentNobodyElseEditsOrCancels(t *testing.T) {
	reader := fakeActors{actor: meetings.Actor{Membership: "reader",
		Departments: map[organizations.DepartmentID]directory.Role{department: directory.RoleDepartmentReader}}}
	outsider := fakeActors{actor: meetings.Actor{Membership: "outsider",
		Departments: map[organizations.DepartmentID]directory.Role{"other": directory.RoleDepartmentManager}}}
	cases := map[string]struct {
		actors     fakeActors
		editWant   error
		cancelWant error
	}{
		"collaborator":        {collaborator(), meetings.ErrEditDenied, meetings.ErrCancelDenied},
		"department reader":   {reader, meetings.ErrEditDenied, meetings.ErrCancelDenied},
		"another department":  {outsider, meetings.ErrMeetingNotFound, meetings.ErrMeetingNotFound},
		"no membership":       {fakeActors{}, meetings.ErrMeetingNotFound, meetings.ErrMeetingNotFound},
		"actor lookup failed": {fakeActors{err: errors.New("down")}, nil, nil},
	}
	for name, c := range cases {
		store, stored := storedMeeting("organizer")
		service := newService(c.actors, store)
		_, editErr := service.Edit(context.Background(), actingMember(), organization, string(stored.ID),
			meetings.Changes{Title: text("New")})
		_, cancelErr := service.Cancel(context.Background(), actingMember(), organization, string(stored.ID))
		if editErr == nil || c.editWant != nil && !errors.Is(editErr, c.editWant) {
			t.Errorf("%s: edit error %v, want %v", name, editErr, c.editWant)
		}
		if cancelErr == nil || c.cancelWant != nil && !errors.Is(cancelErr, c.cancelWant) {
			t.Errorf("%s: cancel error %v, want %v", name, cancelErr, c.cancelWant)
		}
		if len(store.updates) != 0 || len(store.cancellations) != 0 {
			t.Errorf("%s: stored something", name)
		}
	}
}

func TestComponentAnUnknownMeetingCannotBeEditedOrCancelled(t *testing.T) {
	store, _ := storedMeeting("organizer")
	service := newService(manager(), store)

	_, editErr := service.Edit(context.Background(), actingMember(), organization, uuid.NewString(), meetings.Changes{Title: text("New")})
	_, cancelErr := service.Cancel(context.Background(), actingMember(), organization, "not-an-id")

	if !errors.Is(editErr, meetings.ErrMeetingNotFound) || !errors.Is(cancelErr, meetings.ErrMeetingNotFound) {
		t.Fatalf("errors %v, %v", editErr, cancelErr)
	}
}

func TestComponentCancellingKeepsTheMeetingReadableAndRecordsOnlyActorAndTime(t *testing.T) {
	store, stored := storedMeeting("organizer")
	service := newService(manager(), store)

	cancelled, err := service.Cancel(context.Background(), actingMember(), organization, string(stored.ID))

	if err != nil || cancelled.Status != meetings.StatusCancelled || cancelled.Title != "Planning" {
		t.Fatalf("cancelled %+v, error %v", cancelled, err)
	}
	record := store.cancellations[0].Record
	if record.Action != audit.ActionMeetingCancelled || record.Actor != actingMember().User || record.OccurredAt != now() ||
		record.MeetingID != string(stored.ID) || len(record.ChangedFields) != 0 {
		t.Fatalf("record %+v", record)
	}
	read, err := service.Read(context.Background(), actingMember(), organization, string(stored.ID))
	if err != nil || read.Status != meetings.StatusCancelled || read.Title != "Planning" {
		t.Fatalf("read %+v, error %v", read, err)
	}
}

func TestComponentACancelledMeetingRefusesEveryChange(t *testing.T) {
	store, stored := storedMeeting("organizer")
	stored.Status = meetings.StatusCancelled
	store.stored[stored.ID] = stored
	service := newService(manager(), store)

	_, editErr := service.Edit(context.Background(), actingMember(), organization, string(stored.ID), meetings.Changes{Title: text("New")})
	_, cancelErr := service.Cancel(context.Background(), actingMember(), organization, string(stored.ID))

	if !errors.Is(editErr, meetings.ErrMeetingCancelled) || !errors.Is(cancelErr, meetings.ErrMeetingCancelled) {
		t.Fatalf("errors %v, %v", editErr, cancelErr)
	}
	if len(store.updates) != 0 || len(store.cancellations) != 0 {
		t.Fatal("a cancelled meeting must not change")
	}
}

func TestComponentAStoreRefusalBecauseOfACancellationRaceIsReturned(t *testing.T) {
	store, stored := storedMeeting("organizer")
	store.changeErr = meetings.ErrMeetingCancelled

	_, err := newService(manager(), store).Edit(context.Background(), actingMember(), organization, string(stored.ID),
		meetings.Changes{Title: text("New")})

	if !errors.Is(err, meetings.ErrMeetingCancelled) {
		t.Fatalf("error %v", err)
	}
}

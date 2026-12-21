package meetings_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

type pauseRecorder struct {
	pauses      []meetings.RecordingTransition
	resumes     []meetings.RecordingTransition
	takeovers   []meetings.NewTakeover
	nextSegment int
}

func (f *fakeStore) PauseRecording(_ context.Context, pause meetings.RecordingTransition) (meetings.Meeting, error) {
	return f.move(pause, &f.pauses, meetings.StatusPaused)
}

func (f *fakeStore) ResumeRecording(_ context.Context, resume meetings.RecordingTransition) (meetings.Meeting, error) {
	return f.move(resume, &f.resumes, meetings.StatusRecording)
}

func (f *fakeStore) move(change meetings.RecordingTransition, into *[]meetings.RecordingTransition, to meetings.Status) (meetings.Meeting, error) {
	if f.changeErr != nil {
		return meetings.Meeting{}, f.changeErr
	}
	*into = append(*into, change)
	moved := f.stored[change.Meeting]
	moved.Status = to
	f.stored[change.Meeting] = moved
	return moved, nil
}

func TestComponentTheOrganizerPausesARecordingMeetingAndResumesAPausedOne(t *testing.T) {
	store, stored := storedMeeting("organizer")
	stored.Status = meetings.StatusRecording
	store.stored[stored.ID] = stored
	service := newService(organizerIn(directory.RoleCollaborator), store)

	paused, pauseErr := service.Pause(context.Background(), actingMember(), organization, string(stored.ID))
	resumed, resumeErr := service.Resume(context.Background(), actingMember(), organization, string(stored.ID))

	if pauseErr != nil || paused.Status != meetings.StatusPaused || resumeErr != nil || resumed.Status != meetings.StatusRecording {
		t.Fatalf("paused %+v (%v), resumed %+v (%v)", paused, pauseErr, resumed, resumeErr)
	}
	if len(store.pauses) != 1 || len(store.resumes) != 1 {
		t.Fatalf("pauses %+v, resumes %+v", store.pauses, store.resumes)
	}
	got := store.pauses[0]
	if got.Meeting != stored.ID || got.Organization != organization || !got.At.Equal(now()) || got.ID == "" || !store.resumes[0].At.Equal(now()) {
		t.Fatalf("pause %+v", got)
	}
	if len(store.changes) != 0 || len(store.updates) != 0 {
		t.Fatalf("audit records %+v", store.changes)
	}
}

func TestComponentOnlyThePlacedOrganizerPausesOrResumes(t *testing.T) {
	cases := map[string]fakeActors{
		"another manager of the Department":  manager(),
		"a stranger":                         {actor: meetings.Actor{Membership: "x"}},
		"an organizer without an assignment": organizerIn(""),
		"an organizer who only reads":        organizerIn(directory.RoleDepartmentReader),
	}
	wants := map[string]error{
		"another manager of the Department": nil, "a stranger": meetings.ErrMeetingNotFound,
		"an organizer without an assignment": nil, "an organizer who only reads": nil,
	}
	for name, actors := range cases {
		for action, want := range map[string]error{"pause": meetings.ErrPauseDenied, "resume": meetings.ErrResumeDenied} {
			if wants[name] != nil {
				want = wants[name]
			}
			store, stored := storedMeeting("organizer")
			stored.Status = meetings.StatusRecording
			if action == "resume" {
				stored.Status = meetings.StatusPaused
			}
			store.stored[stored.ID] = stored
			service := newService(actors, store)

			var err error
			if action == "pause" {
				_, err = service.Pause(context.Background(), actingMember(), organization, string(stored.ID))
			} else {
				_, err = service.Resume(context.Background(), actingMember(), organization, string(stored.ID))
			}

			if !errors.Is(err, want) || len(store.pauses)+len(store.resumes) != 0 {
				t.Errorf("%s %s: error %v, want %v", name, action, err, want)
			}
		}
	}
}

func TestComponentPausingNeedsARecordingMeetingAndResumingAPausedOneAndTheRefusalNamesTheState(t *testing.T) {
	for _, status := range []meetings.Status{meetings.StatusScheduled, meetings.StatusPaused, meetings.StatusCancelled} {
		store, stored := storedMeeting("organizer")
		stored.Status = status
		store.stored[stored.ID] = stored

		_, err := newService(organizerIn(directory.RoleCollaborator), store).Pause(context.Background(), actingMember(), organization, string(stored.ID))

		var refusal meetings.StateRefusal
		if !errors.Is(err, meetings.ErrMeetingNotRecording) || !errors.As(err, &refusal) || refusal.Current != status || len(store.pauses) != 0 {
			t.Errorf("pause %s: error %v", status, err)
		}
	}
	for _, status := range []meetings.Status{meetings.StatusScheduled, meetings.StatusRecording, meetings.StatusCancelled} {
		store, stored := storedMeeting("organizer")
		stored.Status = status
		store.stored[stored.ID] = stored

		_, err := newService(organizerIn(directory.RoleCollaborator), store).Resume(context.Background(), actingMember(), organization, string(stored.ID))

		var refusal meetings.StateRefusal
		if !errors.Is(err, meetings.ErrMeetingNotPaused) || !errors.As(err, &refusal) || refusal.Current != status || len(store.resumes) != 0 {
			t.Errorf("resume %s: error %v", status, err)
		}
	}
}

func TestComponentThePauseChecksTheOrganizationAndPassesStoreRefusalsOn(t *testing.T) {
	store, stored := storedMeeting("organizer")
	stored.Status = meetings.StatusRecording
	store.stored[stored.ID] = stored
	service := newService(organizerIn(directory.RoleCollaborator), store)

	_, noOrganization := service.Pause(context.Background(), organizations.Member{User: actingMember().User}, organization, string(stored.ID))
	_, missing := service.Pause(context.Background(), actingMember(), organization, "../x")
	store.changeErr = meetings.StateRefusal{Refusal: meetings.ErrMeetingNotRecording, Current: meetings.StatusPaused}
	_, raced := service.Pause(context.Background(), actingMember(), organization, string(stored.ID))

	if !errors.Is(noOrganization, organizations.ErrActiveOrganizationRequired) || !errors.Is(missing, meetings.ErrMeetingNotFound) ||
		!errors.Is(raced, meetings.ErrMeetingNotRecording) {
		t.Fatalf("errors %v, %v, %v", noOrganization, missing, raced)
	}
}

func TestComponentThePolicyLetsOnlyThePlacedOrganizerPauseAndResume(t *testing.T) {
	organizer := meetings.Actor{Membership: "o", Departments: map[organizations.DepartmentID]directory.Role{department: directory.RoleCollaborator}}
	for _, action := range []meetings.Action{meetings.ActionPause, meetings.ActionResume} {
		request := meetings.AccessRequest{Action: action, Department: department, Organizer: "o"}
		other := meetings.AccessRequest{Action: action, Department: department, Organizer: "someone"}
		if !meetings.Allows(organizer, request) || meetings.Allows(organizer, other) {
			t.Errorf("%s: organizer %v, someone else's meeting %v", action, meetings.Allows(organizer, request), meetings.Allows(organizer, other))
		}
	}
}

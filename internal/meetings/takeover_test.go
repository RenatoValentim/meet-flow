package meetings_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func (f *fakeStore) TakeOverRecording(_ context.Context, takeover meetings.NewTakeover) (int, error) {
	if f.changeErr != nil {
		return 0, f.changeErr
	}
	f.takeovers = append(f.takeovers, takeover)
	return f.nextSegment, nil
}

func TestComponentTheOrganizerTakesOverARecordingAndGetsANewDeviceSecretKeptOnlyAsAHash(t *testing.T) {
	for _, status := range []meetings.Status{meetings.StatusRecording, meetings.StatusPaused} {
		store, stored := storedMeeting("organizer")
		stored.Status = status
		store.stored[stored.ID] = stored

		taken, err := newService(organizerIn(directory.RoleCollaborator), store).TakeOverRecording(
			context.Background(), actingMember(), organization, string(stored.ID))

		if err != nil || len(store.takeovers) != 1 || taken.Meeting != stored.ID {
			t.Fatalf("%s: taken %+v, error %v, takeovers %+v", status, taken, err, store.takeovers)
		}
		got := store.takeovers[0]
		if len(taken.DeviceSecret) < 43 || meetings.HashDeviceSecret(taken.DeviceSecret) != got.DeviceSecretHash ||
			got.Meeting != stored.ID || got.Organization != organization {
			t.Fatalf("%s: secret %q, takeover %+v", status, taken.DeviceSecret, got)
		}
		record := got.Record
		if record.Action != audit.ActionRecordingTakenOver || record.Actor != actingMember().User || !record.OccurredAt.Equal(now()) ||
			record.MeetingID != string(stored.ID) || record.OrganizationID != string(organization) || record.ID == "" ||
			len(record.ChangedFields) != 0 {
			t.Fatalf("%s: record %+v", status, record)
		}
	}
}

func TestComponentTheTakeoverTellsTheNewDeviceTheFirstSegmentItMayUse(t *testing.T) {
	store, stored := storedMeeting("organizer")
	stored.Status = meetings.StatusRecording
	store.stored[stored.ID] = stored
	store.nextSegment = 4

	taken, err := newService(organizerIn(directory.RoleCollaborator), store).TakeOverRecording(
		context.Background(), actingMember(), organization, string(stored.ID))

	if err != nil || taken.NextSegment != 4 {
		t.Fatalf("taken %+v, error %v", taken, err)
	}
}

func TestComponentOnlyThePlacedOrganizerTakesOver(t *testing.T) {
	cases := map[string]struct {
		actors fakeActors
		want   error
	}{
		"another manager of the Department":  {manager(), meetings.ErrTakeOverDenied},
		"a stranger":                         {fakeActors{actor: meetings.Actor{Membership: "x"}}, meetings.ErrMeetingNotFound},
		"an organizer without an assignment": {organizerIn(""), meetings.ErrTakeOverDenied},
		"an organizer who only reads":        {organizerIn(directory.RoleDepartmentReader), meetings.ErrTakeOverDenied},
	}
	for name, c := range cases {
		store, stored := storedMeeting("organizer")
		stored.Status = meetings.StatusRecording
		store.stored[stored.ID] = stored

		_, err := newService(c.actors, store).TakeOverRecording(context.Background(), actingMember(), organization, string(stored.ID))

		if !errors.Is(err, c.want) || len(store.takeovers) != 0 {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
}

func TestComponentATakeOverNeedsARecordingOrPausedMeetingAndTheRefusalNamesTheState(t *testing.T) {
	for _, status := range []meetings.Status{meetings.StatusScheduled, meetings.StatusCancelled} {
		store, stored := storedMeeting("organizer")
		stored.Status = status
		store.stored[stored.ID] = stored

		_, err := newService(organizerIn(directory.RoleCollaborator), store).TakeOverRecording(
			context.Background(), actingMember(), organization, string(stored.ID))

		var refusal meetings.StateRefusal
		if !errors.Is(err, meetings.ErrMeetingNotAcceptingAudio) || !errors.As(err, &refusal) || refusal.Current != status ||
			len(store.takeovers) != 0 {
			t.Errorf("%s: error %v", status, err)
		}
	}
}

func TestComponentTheStoreRefusalOfATakeOverReachesTheCaller(t *testing.T) {
	store, stored := storedMeeting("organizer")
	stored.Status = meetings.StatusRecording
	store.stored[stored.ID] = stored
	store.changeErr = meetings.StateRefusal{Refusal: meetings.ErrMeetingNotAcceptingAudio, Current: meetings.StatusCancelled}

	_, err := newService(organizerIn(directory.RoleCollaborator), store).TakeOverRecording(
		context.Background(), actingMember(), organization, string(stored.ID))

	if !errors.Is(err, meetings.ErrMeetingNotAcceptingAudio) {
		t.Fatalf("error %v", err)
	}
}

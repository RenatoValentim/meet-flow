package meetings_test

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

type fakeDiscarding struct {
	discarded []meetings.NewDiscard
	store     *fakeStore
}

func (f *fakeDiscarding) DiscardAudio(
	ctx context.Context, discard meetings.NewDiscard, deleteFiles func(context.Context) error,
) (meetings.Meeting, error) {
	if err := deleteFiles(ctx); err != nil {
		return meetings.Meeting{}, err
	}
	f.discarded = append(f.discarded, discard)
	changed := f.store.stored[discard.Meeting]
	changed.Status, changed.AudioState = meetings.StatusRecorded, meetings.AudioDiscarded
	f.store.stored[discard.Meeting] = changed
	return changed, nil
}

func newDiscardService(actors fakeActors, status meetings.Status) (*meetings.Service, *fakeDiscarding, *fakeAudio, meetings.Meeting) {
	store, stored := storedMeeting("organizer")
	stored.Status = status
	store.stored[stored.ID] = stored
	discarding, audio := &fakeDiscarding{store: store}, &fakeAudio{}
	service := meetings.NewService(meetings.Dependencies{
		Clock: fakeClock{}, Randomness: rand.Reader, Actors: actors, Store: store, Roster: store, Recording: store,
		Finishing: &fakeFinishing{store: store}, Discarding: discarding, Audio: audio,
	})
	return service, discarding, audio, stored
}

func TestComponentTheOrganizerDiscardsAudioAndTheStoreGetsAnAuditRecordWithIdentifiersOnly(t *testing.T) {
	for _, status := range []meetings.Status{meetings.StatusUploading, meetings.StatusRecorded} {
		service, discarding, audio, stored := newDiscardService(organizerIn(directory.RoleCollaborator), status)

		discarded, err := service.DiscardAudio(context.Background(), actingMember(), organization, string(stored.ID), meetings.TranscriptUndecided)

		if err != nil || discarded.AudioState != meetings.AudioDiscarded || len(discarding.discarded) != 1 || len(audio.deleted) != 1 || audio.deleted[0] != stored.ID {
			t.Fatalf("%s: %+v (%v), stored %d, deleted %v", status, discarded, err, len(discarding.discarded), audio.deleted)
		}
		got := discarding.discarded[0]
		if got.Meeting != stored.ID || got.Organization != organization || !got.At.Equal(now()) || got.Record.Action != audit.ActionAudioDiscarded ||
			got.Record.MeetingID != string(stored.ID) || got.Record.Actor != actingMember().User || len(got.Record.ChangedFields) != 0 {
			t.Fatalf("%s: discard %+v", status, got)
		}
	}
}

func TestComponentOnlyThePlacedOrganizerDiscardsAndOnlyAFinishedRecording(t *testing.T) {
	cases := map[string]struct {
		actors fakeActors
		status meetings.Status
		want   error
	}{
		"a manager who is not the organizer": {manager(), meetings.StatusRecorded, meetings.ErrDiscardAudioDenied},
		"an organizer without an assignment": {organizerIn(""), meetings.StatusRecorded, meetings.ErrDiscardAudioDenied},
		"an organizer who only reads":        {organizerIn(directory.RoleDepartmentReader), meetings.StatusRecorded, meetings.ErrDiscardAudioDenied},
		"a stranger":                         {fakeActors{actor: meetings.Actor{Membership: "x"}}, meetings.StatusRecorded, meetings.ErrMeetingNotFound},
		"a recording":                        {organizerIn(directory.RoleCollaborator), meetings.StatusRecording, meetings.ErrAudioNotDiscardable},
		"a paused recording":                 {organizerIn(directory.RoleCollaborator), meetings.StatusPaused, meetings.ErrAudioNotDiscardable},
		"a scheduled meeting":                {organizerIn(directory.RoleCollaborator), meetings.StatusScheduled, meetings.ErrAudioNotDiscardable},
	}
	for name, c := range cases {
		service, discarding, audio, stored := newDiscardService(c.actors, c.status)

		_, err := service.DiscardAudio(context.Background(), actingMember(), organization, string(stored.ID), meetings.TranscriptUndecided)

		if !errors.Is(err, c.want) || len(discarding.discarded) != 0 || len(audio.deleted) != 0 {
			t.Errorf("%s: error %v, stored %d, deleted %v", name, err, len(discarding.discarded), audio.deleted)
		}
	}
}

func TestComponentAFailureDeletingFilesIsReportedAndNothingIsMarked(t *testing.T) {
	service, discarding, audio, stored := newDiscardService(organizerIn(directory.RoleCollaborator), meetings.StatusRecorded)
	audio.deleteErr = errors.New("disk failure")

	_, err := service.DiscardAudio(context.Background(), actingMember(), organization, string(stored.ID), meetings.TranscriptUndecided)

	if !errors.Is(err, audio.deleteErr) || len(discarding.discarded) != 0 {
		t.Fatalf("error %v, stored %d", err, len(discarding.discarded))
	}
}

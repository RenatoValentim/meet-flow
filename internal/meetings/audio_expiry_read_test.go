package meetings_test

import (
	"context"
	"crypto/rand"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func recordedMeeting(state meetings.AudioState) (*fakeStore, meetings.Meeting, time.Time) {
	store, stored := storedMeeting("organizer")
	recordedAt := time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	stored.Status, stored.AudioState, stored.RecordedAt = meetings.StatusRecorded, state, &recordedAt
	store.stored[stored.ID] = stored
	return store, stored, recordedAt
}

func recordedService(store *fakeStore) *meetings.Service {
	return meetings.NewService(meetings.Dependencies{
		Clock: fakeClock{}, Randomness: rand.Reader, Actors: collaborator(), Store: store, Roster: store, Recording: store,
		Finishing: &fakeFinishing{store: store},
	})
}

func TestComponentAReaderSeesAvailableAudioExpireThirtyDaysAfterTheMeetingWasRecorded(t *testing.T) {
	store, stored, recordedAt := recordedMeeting(meetings.AudioAvailable)

	read, err := recordedService(store).Read(context.Background(), actingMember(), organization, string(stored.ID))

	expires := read.AudioExpiresAt()
	if err != nil || expires == nil || !expires.Equal(recordedAt.Add(30*24*time.Hour)) {
		t.Fatalf("expires %v (%v), want %v", expires, err, recordedAt.Add(30*24*time.Hour))
	}
}

func TestComponentNoExpiryIsShownWhenThereIsNoAvailableAudio(t *testing.T) {
	for _, state := range []meetings.AudioState{meetings.AudioExpired, meetings.AudioDiscarded} {
		store, stored, _ := recordedMeeting(state)

		read, err := recordedService(store).Read(context.Background(), actingMember(), organization, string(stored.ID))

		if err != nil || read.AudioExpiresAt() != nil || read.AudioState != state {
			t.Errorf("%s: state %q, expires %v (%v)", state, read.AudioState, read.AudioExpiresAt(), err)
		}
	}
	scheduled, stored := storedMeeting("organizer")
	read, err := recordedService(scheduled).Read(context.Background(), actingMember(), organization, string(stored.ID))
	if err != nil || read.AudioExpiresAt() != nil {
		t.Errorf("a meeting that was never recorded shows expiry %v (%v)", read.AudioExpiresAt(), err)
	}
}

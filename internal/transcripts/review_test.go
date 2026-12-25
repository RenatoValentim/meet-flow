package transcripts_test

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

type fakeReviews struct {
	store  *fakeStore
	stored []transcripts.NewReview
	err    error
}

func (f *fakeReviews) ReviewTranscript(_ context.Context, review transcripts.NewReview) error {
	if f.err != nil {
		return f.err
	}
	f.stored = append(f.stored, review)
	f.store.stored.Review = &transcripts.Review{By: "Editor", At: review.Record.OccurredAt}
	return nil
}

func reviewWith(mayEdit bool, reviews *fakeReviews, randomness io.Reader, revision int) (transcripts.Transcript, error) {
	service := transcripts.NewService(transcripts.Dependencies{
		Clock: fakeClock{}, Randomness: randomness, Store: reviews.store, Reviews: reviews, Sealer: fakeSealer{},
		Meetings: fakeMeetings{mayEdit: mayEdit, meeting: meetings.Meeting{ID: "meeting", Organization: organization}},
	})
	return service.Review(context.Background(), organizations.Member{User: "editor"}, organization, "meeting", revision)
}

func reviewable(status transcripts.Status) *fakeReviews {
	return &fakeReviews{store: &fakeStore{stored: transcripts.StoredTranscript{
		Status: status, Revision: 3, NeedsNewReview: true, Turns: []transcripts.SealedTurn{sealed('1', 0, 1, "a")},
	}}}
}

func TestComponentAReviewIsStoredOnceWithAnAuditRecordOfIdentifiersOnly(t *testing.T) {
	reviews := reviewable(transcripts.StatusReady)

	reviewed, err := reviewWith(true, reviews, rand.Reader, 3)
	again, againErr := reviewWith(true, reviews, rand.Reader, 3)

	want := &transcripts.Review{By: "Editor", At: fakeClock{}.Now()}
	if err != nil || againErr != nil || reviewed.Revision != 3 || !reflect.DeepEqual(reviewed.Review, want) || !reflect.DeepEqual(again.Review, want) {
		t.Fatalf("reviewed %+v (%v), again %+v (%v)", reviewed, err, again, againErr)
	}
	if len(reviews.stored) != 1 {
		t.Fatalf("%d reviews stored, want 1", len(reviews.stored))
	}
	stored := reviews.stored[0]
	record := audit.Record{
		ID: stored.Record.ID, Actor: "editor", Action: audit.ActionTranscriptReviewed, OrganizationID: string(organization),
		OccurredAt: fakeClock{}.Now().Truncate(time.Microsecond), MeetingID: "meeting",
	}
	if stored.Revision != 3 || stored.Meeting != "meeting" || stored.Organization != organization || stored.Record.ID == "" || !reflect.DeepEqual(stored.Record, record) {
		t.Errorf("stored %+v", stored)
	}
}

func TestComponentAReviewIsRefusedWithoutStoringAnything(t *testing.T) {
	for name, c := range map[string]struct {
		mayEdit  bool
		status   transcripts.Status
		revision int
		want     error
	}{
		"reader":   {false, transcripts.StatusReady, 3, meetings.ErrEditDenied},
		"outdated": {true, transcripts.StatusReady, 2, transcripts.ErrTranscriptChanged},
		"ahead":    {true, transcripts.StatusReady, 4, transcripts.ErrTranscriptChanged},
		"unready":  {true, transcripts.StatusInProgress, 3, transcripts.ErrNotReady},
		"none":     {true, transcripts.StatusUnavailable, 3, transcripts.ErrNotReady},
	} {
		reviews := reviewable(c.status)
		if _, err := reviewWith(c.mayEdit, reviews, rand.Reader, c.revision); !errors.Is(err, c.want) || len(reviews.stored) != 0 {
			t.Errorf("%s: error %v, want %v, stored %d", name, err, c.want, len(reviews.stored))
		}
	}
}

func TestComponentAReviewThatCannotBeRecordedOrStoredIsReturned(t *testing.T) {
	reviews := reviewable(transcripts.StatusReady)
	if _, err := reviewWith(true, reviews, strings.NewReader(""), 3); err == nil || len(reviews.stored) != 0 {
		t.Errorf("without randomness: error %v, stored %d", err, len(reviews.stored))
	}
	reviews.err = transcripts.ErrTranscriptChanged
	if _, err := reviewWith(true, reviews, rand.Reader, 3); !errors.Is(err, transcripts.ErrTranscriptChanged) {
		t.Errorf("changed meanwhile: %v", err)
	}
}

package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const countReviewRecords = `SELECT count(*) FROM audit_records WHERE meeting_id = $1 AND action = 'transcript_reviewed'`

func (s expirySetting) review(ctx context.Context, owner tenant, meeting string, revision int) error {
	return s.store.ReviewTranscript(ctx, transcripts.NewReview{
		Waiting: claimOf(owner, meeting, storeNow()).Waiting, Revision: revision,
		Record: audit.Record{
			ID: uuid.NewString(), Actor: identity.UserID(owner.user), Action: audit.ActionTranscriptReviewed,
			OrganizationID: owner.organization, OccurredAt: storeNow(), MeetingID: meeting,
		},
	})
}

func (s expirySetting) reviewed(ctx context.Context, t *testing.T, owner tenant, meeting string) {
	t.Helper()
	if err := s.review(ctx, owner, meeting, s.transcript(ctx, t, owner, meeting).Revision); err != nil {
		t.Fatalf("review: %v", err)
	}
}

func TestIntegrationAReviewNamesWhoMadeItAndAnyChangeRemovesOnlyThatOne(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id, neighbour := s.completed(ctx, t, s.first), s.completed(ctx, t, s.first)
	if fresh := s.transcript(ctx, t, s.first, id); fresh.Revision != 0 || fresh.Review != nil || fresh.NeedsNewReview {
		t.Fatalf("fresh %+v", fresh)
	}
	s.reviewed(ctx, t, s.first, neighbour)
	if untouched := s.transcript(ctx, t, s.first, id); untouched.Review != nil {
		t.Fatalf("reviewing another meeting reviewed this one: %+v", untouched.Review)
	}

	for name, change := range map[string]func(){
		"voice name": func() { s.changeVoiceName(ctx, t, s.first, id, 1, "ana") },
		"turn": func() {
			if err := s.correct(ctx, s.first, id, 1, 1, "corrected"); err != nil {
				t.Fatalf("correct: %v", err)
			}
		},
	} {
		s.reviewed(ctx, t, s.first, id)
		before := s.transcript(ctx, t, s.first, id)
		if before.Review == nil || before.Review.By == "" || before.Review.At.IsZero() || before.NeedsNewReview {
			t.Fatalf("%s: reviewed %+v", name, before)
		}
		change()
		if after := s.transcript(ctx, t, s.first, id); after.Review != nil || !after.NeedsNewReview || after.Revision != before.Revision+1 {
			t.Errorf("%s: after the change %+v", name, after)
		}
	}
	s.changeVoiceName(ctx, t, s.first, id, 1, "bia")

	if after := s.transcript(ctx, t, s.first, id); !after.NeedsNewReview || after.Revision != 3 {
		t.Errorf("after one more change %+v", after)
	}
	if kept := s.transcript(ctx, t, s.first, neighbour); kept.Review == nil || kept.Revision != 0 {
		t.Errorf("the other meeting has %+v", kept)
	}
	if records := s.count(ctx, t, countReviewRecords, id); records != 2 {
		t.Errorf("%d Audit Records, want 2", records)
	}
}

func TestIntegrationAReviewIsRefusedWhenOutdatedRepeatedCrossedOrEarly(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	changed, repeated, crossed := s.completed(ctx, t, s.first), s.completed(ctx, t, s.first), s.completed(ctx, t, s.first)
	unready := s.seedTranscript(ctx, t, s.first, "in_progress", storeNow())
	s.changeVoiceName(ctx, t, s.first, changed, 1, "ana")
	s.reviewed(ctx, t, s.first, repeated)

	for name, c := range map[string]struct {
		owner   tenant
		meeting string
		records int
	}{
		"outdated": {s.first, changed, 0}, "repeated": {s.first, repeated, 1}, "crossed": {s.second, crossed, 0}, "early": {s.first, unready, 0},
	} {
		if err := s.review(ctx, c.owner, c.meeting, 0); !errors.Is(err, transcripts.ErrTranscriptChanged) {
			t.Errorf("%s: %v", name, err)
		}
		if records := s.count(ctx, t, countReviewRecords, c.meeting); records != c.records {
			t.Errorf("%s: %d Audit Records, want %d", name, records, c.records)
		}
	}
	if found := s.transcript(ctx, t, s.first, crossed); found.Review != nil {
		t.Errorf("another Organization reviewed it: %+v", found.Review)
	}
}

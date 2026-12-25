package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const countRetryAudit = `SELECT count(*) FROM audit_records WHERE meeting_id = $1 AND action = 'transcript_retried' AND actor_user_id = $2`

func (s expirySetting) retry(ctx context.Context, t *testing.T, owner tenant, meeting string, at time.Time) bool {
	t.Helper()
	waiting := claimOf(owner, meeting, at).Waiting
	retried, err := s.store.RetryTranscript(ctx, transcripts.NewRetry{
		Waiting: waiting, At: at, Since: at.Add(-24 * time.Hour), Limit: 2,
		Record: audit.Record{
			ID: uuid.NewString(), Actor: identity.UserID(s.first.user), Action: audit.ActionTranscriptRetried, OrganizationID: owner.organization,
			OccurredAt: at, MeetingID: meeting,
		},
	})
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	return retried
}

func (s expirySetting) failed(ctx context.Context, t *testing.T, claim transcripts.Claim) {
	t.Helper()
	if !s.claim(ctx, t, claim) {
		t.Fatal("the Transcript could not be claimed")
	}
	if err := s.store.FailTranscript(ctx, claim); err != nil {
		t.Fatalf("fail: %v", err)
	}
}

func TestIntegrationAttemptsAreCountedAndAReleasedOneIsNot(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	now := storeNow()
	id := s.seedTranscript(ctx, t, s.first, "in_progress", now)
	neighbour := s.seedTranscript(ctx, t, s.first, "in_progress", now)

	first := claimOf(s.first, id, now)
	numbers := []int{s.attempt(ctx, t, first), s.attempt(ctx, t, claimOf(s.first, id, now))}
	if err := s.store.ReleaseTranscript(ctx, first); err != nil {
		t.Fatalf("release: %v", err)
	}
	second := claimOf(s.first, id, now)
	numbers = append(numbers, s.attempt(ctx, t, second), s.attempt(ctx, t, claimOf(s.first, id, now.Add(time.Hour))), s.attempt(ctx, t, claimOf(s.first, neighbour, now)))

	for i, want := range []int{1, 0, 1, 2, 1} {
		if numbers[i] != want {
			t.Errorf("attempts %v, want [1 0 1 2 1]", numbers)
			break
		}
	}
}

func TestIntegrationAPostponedTranscriptWaitsAndOnlyItsJobPostponesIt(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	now := storeNow()
	id := s.seedTranscript(ctx, t, s.first, "in_progress", now)
	neighbour := s.seedTranscript(ctx, t, s.first, "in_progress", now)
	claim, other := claimOf(s.first, id, now), claimOf(s.first, neighbour, now)
	s.claim(ctx, t, claim)
	s.claim(ctx, t, other)
	stranger := claim
	stranger.Job = uuid.NewString()

	for _, c := range []struct {
		claim transcripts.Claim
		until time.Time
	}{{claim, now.Add(10 * time.Minute)}, {stranger, now}} {
		if err := s.store.PostponeTranscript(ctx, c.claim, c.until); err != nil {
			t.Fatalf("postpone: %v", err)
		}
	}

	early, err := s.store.WaitingTranscripts(ctx, now.Add(9*time.Minute))
	due, dueErr := s.store.WaitingTranscripts(ctx, now.Add(10*time.Minute))
	if err != nil || dueErr != nil || len(early) != 0 || len(due) != 1 || due[0] != claim.Waiting {
		t.Errorf("early %+v (%v), due %+v (%v)", early, err, due, dueErr)
	}
	if s.claim(ctx, t, claimOf(s.first, id, now.Add(9*time.Minute))) || !s.claim(ctx, t, claimOf(s.first, id, now.Add(10*time.Minute))) {
		t.Error("the Transcript was taken early, or not when due")
	}
}

func TestIntegrationAJobThatEndedCannotPutOffOrReleaseAFailedTranscript(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	now := storeNow()
	id := s.seedTranscript(ctx, t, s.first, "in_progress", now)
	claim := claimOf(s.first, id, now)
	s.failed(ctx, t, claim)
	if err := s.store.PostponeTranscript(ctx, claim, now.Add(time.Hour)); err != nil {
		t.Fatalf("postpone: %v", err)
	}
	if err := s.store.ReleaseTranscript(ctx, claim); err != nil {
		t.Fatalf("release: %v", err)
	}

	var attempts int
	var held *time.Time
	if err := s.database.owner.QueryRow(ctx, `SELECT attempts, held_until FROM transcripts WHERE meeting_id = $1`, id).Scan(&attempts, &held); err != nil {
		t.Fatalf("read attempts: %v", err)
	}
	if attempts != 1 || held != nil {
		t.Errorf("%d attempts, held until %v", attempts, held)
	}
}

func TestIntegrationARetryStartsTheAttemptsOverAndIsRefusedAtTheLimitUntilItIsADayOld(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	now := storeNow()
	id := s.seedTranscript(ctx, t, s.first, "in_progress", now)
	neighbour := s.seedTranscript(ctx, t, s.first, "failed", now)
	unfinished := s.retry(ctx, t, s.first, id, now)
	s.failed(ctx, t, claimOf(s.first, id, now))

	accepted := s.retry(ctx, t, s.first, id, now)
	twice := s.retry(ctx, t, s.first, id, now)
	second := claimOf(s.first, id, now)
	attempt := s.attempt(ctx, t, second)
	if err := s.store.FailTranscript(ctx, second); err != nil {
		t.Fatalf("fail: %v", err)
	}
	again := s.retry(ctx, t, s.first, id, now.Add(time.Hour))
	s.failed(ctx, t, claimOf(s.first, id, now.Add(time.Hour)))
	limited := s.retry(ctx, t, s.first, id, now.Add(24*time.Hour-time.Second))
	later := s.retry(ctx, t, s.first, id, now.Add(24*time.Hour))

	if unfinished || !accepted || twice || attempt != 1 || !again || limited || !later {
		t.Errorf("unfinished %v, accepted %v, twice %v, attempt %d, again %v, limited %v, later %v", unfinished, accepted, twice, attempt, again, limited, later)
	}
	if found := s.transcript(ctx, t, s.first, id); len(found.RetriedAt) != 3 || !found.RetriedAt[0].Equal(now) {
		t.Errorf("retried at %v", found.RetriedAt)
	}
	if found := s.transcript(ctx, t, s.first, neighbour); found.Status != transcripts.StatusFailed || len(found.RetriedAt) != 0 {
		t.Errorf("another meeting's Transcript is %+v", found)
	}
	var records int
	if err := s.database.owner.QueryRow(ctx, countRetryAudit, id, s.first.user).Scan(&records); err != nil || records != 3 {
		t.Errorf("%d Audit Records (%v), want 3", records, err)
	}
}

func TestIntegrationARetryIsRefusedWithoutAudioAndFromAnotherOrganization(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	now := storeNow()
	id := s.seedTranscript(ctx, t, s.first, "failed", now)
	crossed := s.retry(ctx, t, s.second, id, now)
	tag, err := s.database.owner.Exec(ctx, makeRecorded, id, "expired", now)
	requireExec(t, tag, err)

	if crossed || s.retry(ctx, t, s.first, id, now) || s.transcript(ctx, t, s.first, id).Status != transcripts.StatusFailed {
		t.Errorf("crossed %v, transcript %+v", crossed, s.transcript(ctx, t, s.first, id))
	}
	if seen := s.transcript(ctx, t, s.second, id); seen.Status != transcripts.StatusUnavailable {
		t.Errorf("another Organization sees %+v", seen)
	}
}

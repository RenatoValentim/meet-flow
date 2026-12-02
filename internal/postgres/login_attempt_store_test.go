package postgres_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func TestIntegrationClaimReservesTriesUpToTheLimit(t *testing.T) {
	ctx := context.Background()
	store, admin := newStoreWithAdmin(ctx, t)
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	if err := store.CreateLoginAttempt(ctx, identity.NewLoginAttempt{Hash: hashOf(1), User: admin.UserID, ExpiresAt: now.Add(time.Minute)}); err != nil {
		t.Fatalf("create attempt: %v", err)
	}

	for want := 1; want <= 3; want++ {
		claim, err := store.ClaimSecondFactorTry(ctx, hashOf(1), now, 3)
		if err != nil || claim.TriesUsed != want || claim.UserID != admin.UserID {
			t.Fatalf("claim %d: %+v, error %v", want, claim, err)
		}
	}
	if _, err := store.ClaimSecondFactorTry(ctx, hashOf(1), now, 3); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("claim past the limit: error = %v", err)
	}
}

func TestIntegrationClaimRefusesExpiredAndUnknownAttempts(t *testing.T) {
	ctx := context.Background()
	store, admin := newStoreWithAdmin(ctx, t)
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	if err := store.CreateLoginAttempt(ctx, identity.NewLoginAttempt{Hash: hashOf(1), User: admin.UserID, ExpiresAt: now}); err != nil {
		t.Fatalf("create attempt: %v", err)
	}

	if _, err := store.ClaimSecondFactorTry(ctx, hashOf(1), now, 5); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("expired attempt: error = %v", err)
	}
	if _, err := store.ClaimSecondFactorTry(ctx, hashOf(2), now, 5); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("unknown attempt: error = %v", err)
	}
}

func TestIntegrationConcurrentClaimsNeverExceedTheLimit(t *testing.T) {
	ctx := context.Background()
	store, admin := newStoreWithAdmin(ctx, t)
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	if err := store.CreateLoginAttempt(ctx, identity.NewLoginAttempt{Hash: hashOf(1), User: admin.UserID, ExpiresAt: now.Add(time.Minute)}); err != nil {
		t.Fatalf("create attempt: %v", err)
	}

	var claimed atomic.Int32
	var group sync.WaitGroup
	for range 12 {
		group.Go(func() {
			if _, err := store.ClaimSecondFactorTry(ctx, hashOf(1), now, 5); err == nil {
				claimed.Add(1)
			}
		})
	}
	group.Wait()
	if claimed.Load() != 5 {
		t.Fatalf("claimed %d tries, want 5", claimed.Load())
	}
}

func TestIntegrationAcceptStepOnlyMovesForward(t *testing.T) {
	ctx := context.Background()
	store, admin := newStoreWithAdmin(ctx, t)

	for _, c := range []struct {
		step int64
		want bool
	}{{100, true}, {100, false}, {99, false}, {101, true}} {
		got, err := store.AcceptSecondFactorStep(ctx, admin.UserID, c.step)
		if err != nil || got != c.want {
			t.Errorf("step %d: accepted %v, error %v", c.step, got, err)
		}
	}
}

func TestIntegrationConcurrentAcceptOfOneStepHasOneWinner(t *testing.T) {
	ctx := context.Background()
	store, admin := newStoreWithAdmin(ctx, t)

	var winners atomic.Int32
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if accepted, err := store.AcceptSecondFactorStep(ctx, admin.UserID, 500); err == nil && accepted {
				winners.Add(1)
			}
		})
	}
	group.Wait()
	if winners.Load() != 1 {
		t.Fatalf("winners = %d", winners.Load())
	}
}

func TestIntegrationDeleteLoginAttemptRemovesIt(t *testing.T) {
	ctx := context.Background()
	store, admin := newStoreWithAdmin(ctx, t)
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	if err := store.CreateLoginAttempt(ctx, identity.NewLoginAttempt{Hash: hashOf(1), User: admin.UserID, ExpiresAt: now.Add(time.Minute)}); err != nil {
		t.Fatalf("create attempt: %v", err)
	}
	if err := store.DeleteLoginAttempt(ctx, hashOf(1)); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := store.ClaimSecondFactorTry(ctx, hashOf(1), now, 5); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("error = %v", err)
	}
}

package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func TestIntegrationPromoteConsumesTheAttemptOnce(t *testing.T) {
	ctx := context.Background()
	store, admin := newStoreWithAdmin(ctx, t)
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	expires := now.Add(8 * time.Hour)
	if err := store.CreateLoginAttempt(ctx, identity.NewLoginAttempt{Hash: hashOf(1), User: admin.UserID, ExpiresAt: now.Add(time.Minute)}); err != nil {
		t.Fatalf("create attempt: %v", err)
	}

	promoted, err := store.PromoteLoginAttempt(ctx, hashOf(1), hashOf(2), now, identity.StartedSession{ExpiresAt: expires})
	if err != nil || !promoted {
		t.Fatalf("first promote: %v, error %v", promoted, err)
	}
	promoted, err = store.PromoteLoginAttempt(ctx, hashOf(1), hashOf(3), now, identity.StartedSession{ExpiresAt: expires})
	if err != nil || promoted {
		t.Fatalf("second promote: %v, error %v", promoted, err)
	}
	session, err := store.FindActiveSession(ctx, hashOf(2), now)
	if err != nil || session.UserID != admin.UserID || !session.ExpiresAt.Equal(expires) {
		t.Fatalf("session %+v, error %v", session, err)
	}
	if _, err := store.FindActiveSession(ctx, hashOf(3), now); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("session from a consumed attempt: error = %v", err)
	}
}

func TestIntegrationPromoteRefusesAnExpiredAttempt(t *testing.T) {
	ctx := context.Background()
	store, admin := newStoreWithAdmin(ctx, t)
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	if err := store.CreateLoginAttempt(ctx, identity.NewLoginAttempt{Hash: hashOf(1), User: admin.UserID, ExpiresAt: now}); err != nil {
		t.Fatalf("create attempt: %v", err)
	}
	promoted, err := store.PromoteLoginAttempt(ctx, hashOf(1), hashOf(2), now, identity.StartedSession{ExpiresAt: now.Add(time.Hour)})
	if err != nil || promoted {
		t.Fatalf("promoted %v, error %v", promoted, err)
	}
}

func TestIntegrationSessionEndsAndExpires(t *testing.T) {
	ctx := context.Background()
	store, admin := newStoreWithAdmin(ctx, t)
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	expires := now.Add(time.Hour)
	for _, seed := range []byte{1, 3} {
		if err := store.CreateLoginAttempt(ctx, identity.NewLoginAttempt{Hash: hashOf(seed), User: admin.UserID, ExpiresAt: now.Add(time.Minute)}); err != nil {
			t.Fatalf("create attempt: %v", err)
		}
		if _, err := store.PromoteLoginAttempt(ctx, hashOf(seed), hashOf(seed+1), now, identity.StartedSession{ExpiresAt: expires}); err != nil {
			t.Fatalf("promote: %v", err)
		}
	}

	if _, err := store.FindActiveSession(ctx, hashOf(2), expires); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("expired session: error = %v", err)
	}
	if ended, err := store.DeleteActiveSession(ctx, hashOf(2), expires); err != nil || ended {
		t.Errorf("ending an expired session: %v, error %v", ended, err)
	}
	if ended, err := store.DeleteActiveSession(ctx, hashOf(4), now); err != nil || !ended {
		t.Errorf("ending a live session: %v, error %v", ended, err)
	}
	if _, err := store.FindActiveSession(ctx, hashOf(4), now); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("ended session: error = %v", err)
	}
}

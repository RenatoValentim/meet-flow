package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func TestIntegrationARecoveryCompletesOnlyOnce(t *testing.T) {
	ctx := context.Background()
	store, admin := newStoreWithAdmin(ctx, t)
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	if err := store.CreateRecovery(ctx, hashOf(7), admin.UserID, now.Add(30*time.Minute)); err != nil {
		t.Fatalf("create recovery: %v", err)
	}
	change := identity.NewPassword{Recovery: hashOf(7), User: admin.UserID, PasswordHash: "new-hash", At: now}

	first, err := store.CompletePasswordRecovery(ctx, change)
	if err != nil || !first {
		t.Fatalf("first completion: %v, %v", first, err)
	}
	change.PasswordHash = "other-hash"
	if again, err := store.CompletePasswordRecovery(ctx, change); err != nil || again {
		t.Fatalf("second completion: %v, %v", again, err)
	}
	if _, err := store.FindRecovery(ctx, hashOf(7), now, 5); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("a used recovery is still found: %v", err)
	}
}

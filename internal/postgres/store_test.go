package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

func hashOf(seed byte) identity.TokenHash {
	var hash identity.TokenHash
	hash[0] = seed
	return hash
}

func newStoreWithAdmin(ctx context.Context, t *testing.T) (*postgres.Store, identity.NewPlatformAdmin) {
	t.Helper()
	pool := openPool(ctx, t)
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := postgres.NewStore(pool)
	admin := identity.NewPlatformAdmin{
		UserID:       identity.UserID(uuid.NewString()),
		Email:        "admin@nicfilms.example",
		PasswordHash: "stored-hash",
		SealedSecret: []byte("sealed"),
	}
	if err := store.CreateFirstPlatformAdmin(ctx, admin); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	return store, admin
}

func TestIntegrationFindCredentialsReturnsOnlyPlatformAdmins(t *testing.T) {
	ctx := context.Background()
	store, admin := newStoreWithAdmin(ctx, t)

	found, err := store.FindCredentials(ctx, admin.Email, time.Now())
	if err != nil || found.UserID != admin.UserID || found.PasswordHash != admin.PasswordHash {
		t.Fatalf("found %+v, error %v", found, err)
	}
	if _, err := store.FindCredentials(ctx, "nobody@nicfilms.example", time.Now()); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("unknown email: error = %v", err)
	}
}

func TestIntegrationSecondPlatformAdminIsRefused(t *testing.T) {
	ctx := context.Background()
	store, admin := newStoreWithAdmin(ctx, t)

	second := admin
	second.UserID = identity.UserID(uuid.NewString())
	second.Email = "second@nicfilms.example"
	if err := store.CreateFirstPlatformAdmin(ctx, second); !errors.Is(err, identity.ErrPlatformAdminExists) {
		t.Fatalf("error = %v", err)
	}
	if _, err := store.FindCredentials(ctx, second.Email, time.Now()); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("refused admin was stored: %v", err)
	}
}

func TestIntegrationStoreReportsAnUnavailableDatabase(t *testing.T) {
	store, admin := newStoreWithAdmin(context.Background(), t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	now := time.Now()

	operations := map[string]func() error{
		"find credentials": func() error { _, err := store.FindCredentials(ctx, admin.Email, time.Now()); return err },
		"create attempt": func() error {
			return store.CreateLoginAttempt(ctx, identity.NewLoginAttempt{Hash: hashOf(1), User: admin.UserID, ExpiresAt: now})
		},
		"claim":          func() error { _, err := store.ClaimSecondFactorTry(ctx, hashOf(1), now, 5); return err },
		"accept":         func() error { _, err := store.AcceptSecondFactorStep(ctx, admin.UserID, 1); return err },
		"delete attempt": func() error { return store.DeleteLoginAttempt(ctx, hashOf(1)) },
		"promote": func() error {
			_, err := store.PromoteLoginAttempt(ctx, hashOf(1), hashOf(2), now, identity.StartedSession{ExpiresAt: now})
			return err
		},
		"find session":   func() error { _, err := store.FindActiveSession(ctx, hashOf(1), now); return err },
		"delete session": func() error { _, err := store.DeleteActiveSession(ctx, hashOf(1), now); return err },
		"create admin":   func() error { return store.CreateFirstPlatformAdmin(ctx, admin) },
	}
	for name, operation := range operations {
		err := operation()
		if err == nil || errors.Is(err, identity.ErrNotFound) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

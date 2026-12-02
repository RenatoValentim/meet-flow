package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

const (
	insertRivalUser = `INSERT INTO users (id, email, password_hash, sealed_second_factor_secret)
		VALUES ($1, 'rival@nicfilms.example', 'rival-hash', 'rival-secret')`
	insertRivalAdmin  = `INSERT INTO platform_admins (user_id) VALUES ($1)`
	countBlockedLocks = `SELECT count(*) FROM pg_locks
		WHERE NOT granted AND relation = 'platform_admins'::regclass
		AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`
)

func awaitBlockedOnPlatformAdmins(ctx context.Context, t *testing.T, pool *pgxpool.Pool, finished <-chan error) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-finished:
			t.Fatalf("the creator did not wait for the uncommitted rival: error = %v", err)
		default:
		}
		var blocked int
		if err := pool.QueryRow(ctx, countBlockedLocks).Scan(&blocked); err != nil {
			t.Fatalf("read locks: %v", err)
		}
		if blocked > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the creator never waited on the platform admins table")
}

func TestIntegrationFirstPlatformAdminWaitsForAnUncommittedRival(t *testing.T) {
	ctx := context.Background()
	pool := openPool(ctx, t)
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := postgres.NewStore(pool)

	rival, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin rival: %v", err)
	}
	defer func() { _ = rival.Rollback(ctx) }()
	rivalID := uuid.NewString()
	if _, err := rival.Exec(ctx, insertRivalUser, rivalID); err != nil {
		t.Fatalf("insert rival user: %v", err)
	}
	if _, err := rival.Exec(ctx, insertRivalAdmin, rivalID); err != nil {
		t.Fatalf("insert rival admin: %v", err)
	}

	finished := make(chan error, 1)
	go func() {
		finished <- store.CreateFirstPlatformAdmin(ctx, identity.NewPlatformAdmin{
			UserID:       identity.UserID(uuid.NewString()),
			Email:        "admin@nicfilms.example",
			PasswordHash: "stored-hash",
			SealedSecret: []byte("sealed"),
		})
	}()
	awaitBlockedOnPlatformAdmins(ctx, t, pool, finished)

	if err := rival.Commit(ctx); err != nil {
		t.Fatalf("commit rival: %v", err)
	}
	select {
	case err := <-finished:
		if !errors.Is(err, identity.ErrPlatformAdminExists) {
			t.Fatalf("error = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the creator did not finish after the rival committed")
	}
}

package postgres_test

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/RenatoValentim/meet-flow/internal/pgtest"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

func TestMain(m *testing.M) {
	os.Exit(pgtest.Main(m))
}

func TestIntegrationMigrateRecordsEachVersionOnce(t *testing.T) {
	ctx := context.Background()
	pool := openPool(ctx, t)

	for range 2 {
		if err := postgres.Migrate(ctx, pool); err != nil {
			t.Fatalf("migrate: %v", err)
		}
	}

	var total, distinct int
	err := pool.QueryRow(ctx, "SELECT count(*), count(DISTINCT version) FROM schema_migrations").
		Scan(&total, &distinct)
	if err != nil {
		t.Fatalf("read versions: %v", err)
	}
	if total == 0 || total != distinct {
		t.Fatalf("recorded versions: total %d, distinct %d", total, distinct)
	}
}

func TestIntegrationMigrateIsSafeWhenRunConcurrently(t *testing.T) {
	ctx := context.Background()
	pool := openPool(ctx, t)

	var group sync.WaitGroup
	failures := make(chan error, 4)
	for range 4 {
		group.Go(func() {
			if err := postgres.Migrate(ctx, pool); err != nil {
				failures <- err
			}
		})
	}
	group.Wait()
	close(failures)

	for err := range failures {
		t.Errorf("concurrent migrate: %v", err)
	}
}

func TestIntegrationMigrateReportsAnUnavailableDatabase(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	pool := openPool(context.Background(), t)
	cancel()

	if err := postgres.Migrate(ctx, pool); err == nil {
		t.Fatal("migrate succeeded with a canceled context")
	}
}

func openPool(ctx context.Context, t *testing.T) *pgxpool.Pool {
	t.Helper()
	return openPoolTo(ctx, t, pgtest.Database(t))
}

func openMigratedPool(ctx context.Context, t *testing.T) *pgxpool.Pool {
	t.Helper()
	return openPoolTo(ctx, t, pgtest.MigratedDatabase(t))
}

func openPoolTo(ctx context.Context, t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

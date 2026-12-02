package pgtest_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/pgtest"
)

func TestMain(m *testing.M) {
	os.Exit(pgtest.Main(m))
}

func TestIntegrationDatabasesAreIsolatedFromEachOther(t *testing.T) {
	ctx := context.Background()
	first := connect(ctx, t, pgtest.Database(t))
	second := connect(ctx, t, pgtest.Database(t))

	if _, err := first.Exec(ctx, "CREATE TABLE only_in_first (id int)"); err != nil {
		t.Fatalf("create table: %v", err)
	}

	var found bool
	err := second.QueryRow(ctx, "SELECT to_regclass('only_in_first') IS NOT NULL").Scan(&found)
	if err != nil {
		t.Fatalf("look up table: %v", err)
	}
	if found {
		t.Fatal("a table created in one test database is visible in another")
	}
}

func TestIntegrationDatabaseRunsPostgres18(t *testing.T) {
	ctx := context.Background()
	conn := connect(ctx, t, pgtest.Database(t))

	var major int
	err := conn.QueryRow(ctx, "SELECT current_setting('server_version_num')::int / 10000").Scan(&major)
	if err != nil {
		t.Fatalf("read server version: %v", err)
	}
	if major != 18 {
		t.Fatalf("server major version = %d, want 18", major)
	}
}

func connect(ctx context.Context, t *testing.T, dsn string) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() {
		if err := conn.Close(context.Background()); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return conn
}

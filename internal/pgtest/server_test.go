package pgtest_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/pgtest"
)

func TestStartServerReturnsTheProvidedServer(t *testing.T) {
	t.Setenv(pgtest.ServerVariable, "postgres://provided")

	got, err := pgtest.StartServer(context.Background())
	if err != nil {
		t.Fatalf("start server: %v", err)
	}

	if got != "postgres://provided" {
		t.Fatalf("server = %q", got)
	}
}

func databaseExists(ctx context.Context, t *testing.T, conn *pgx.Conn, name string) bool {
	t.Helper()
	var exists bool
	err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&exists)
	if err != nil {
		t.Fatalf("look up database: %v", err)
	}
	return exists
}

func TestDropTestDatabasesRefusesToRunWithoutAScope(t *testing.T) {
	t.Setenv(pgtest.ScopeVariable, "")

	err := pgtest.DropTestDatabases(context.Background(), "postgres://postgres@127.0.0.1:1/postgres?connect_timeout=1")

	if err == nil || !strings.Contains(err.Error(), "scope") {
		t.Fatalf("error = %v, want a refusal that names the missing scope", err)
	}
}

func TestIntegrationDropTestDatabasesLeavesOtherRunsAlone(t *testing.T) {
	if testing.Short() {
		t.Skip("needs Postgres")
	}
	ctx := context.Background()
	admin := os.Getenv(pgtest.ServerVariable)
	conn := connect(ctx, t, admin)
	unique := strings.ReplaceAll(uuid.NewString(), "-", "")
	scope := "s" + unique + "_"
	inScope, otherRun := "test_"+scope+"a", "test_other"+unique
	for _, name := range []string{inScope, otherRun} {
		if _, err := conn.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s", name)); err != nil {
			t.Fatalf("create database: %v", err)
		}
		t.Cleanup(func() {
			_, _ = conn.Exec(context.Background(), fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", name))
		})
	}
	t.Setenv(pgtest.ScopeVariable, scope)

	if err := pgtest.DropTestDatabases(ctx, admin); err != nil {
		t.Fatalf("drop databases: %v", err)
	}

	if databaseExists(ctx, t, conn, inScope) {
		t.Fatal("the database of this run still exists")
	}
	if !databaseExists(ctx, t, conn, otherRun) {
		t.Fatal("a database of another run was dropped")
	}
}

func TestIntegrationDatabaseNamesCarryTheScope(t *testing.T) {
	scope := "s" + strings.ReplaceAll(uuid.NewString(), "-", "") + "_"
	t.Setenv(pgtest.ScopeVariable, scope)

	dsn := pgtest.Database(t)

	if !strings.Contains(dsn, "/test_"+scope) {
		t.Fatalf("connection string %q does not carry the scope", dsn)
	}
}

func TestIntegrationDropDatabasesRemovesOnlyMatchingDatabases(t *testing.T) {
	if testing.Short() {
		t.Skip("needs Postgres")
	}
	ctx := context.Background()
	admin := os.Getenv(pgtest.ServerVariable)
	conn := connect(ctx, t, admin)
	unique := strings.ReplaceAll(uuid.NewString(), "-", "")
	prefix := "drop_" + unique + "_"
	matching, kept := prefix+"a", "keep_"+unique
	for _, name := range []string{matching, kept} {
		if _, err := conn.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s", name)); err != nil {
			t.Fatalf("create database: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(context.Background(), fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", kept))
		_, _ = conn.Exec(context.Background(), fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", matching))
	})

	if err := pgtest.DropDatabasesWithPrefix(ctx, admin, prefix); err != nil {
		t.Fatalf("drop databases: %v", err)
	}

	if databaseExists(ctx, t, conn, matching) {
		t.Fatal("the matching database still exists")
	}
	if !databaseExists(ctx, t, conn, kept) {
		t.Fatal("a database outside the prefix was dropped")
	}
}

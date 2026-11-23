package pgtest

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

const databaseNamePrefix = "test_"

// Database creates an empty database used only by t, drops it when t ends, and returns its
// connection string. It skips t in short mode and fails t when Main did not start a container.
func Database(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("needs Postgres")
	}
	admin := os.Getenv(adminDSNVariable)
	if admin == "" {
		t.Fatal("pgtest.Main must run from TestMain")
	}

	name := databaseNamePrefix + os.Getenv(ScopeVariable) + strings.ToLower(rand.Text())
	runAdminStatement(t, admin, fmt.Sprintf("CREATE DATABASE %s", name))
	t.Cleanup(func() {
		runAdminStatement(t, admin, fmt.Sprintf("DROP DATABASE %s WITH (FORCE)", name))
	})

	dsn, err := url.Parse(admin)
	if err != nil {
		t.Fatalf("parse admin connection string: %v", err)
	}
	dsn.Path = name
	return dsn.String()
}

func runAdminStatement(t *testing.T, dsn, statement string) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect as admin: %v", err)
	}
	defer func() {
		if err := conn.Close(ctx); err != nil {
			t.Errorf("close admin connection: %v", err)
		}
	}()
	if _, err := conn.Exec(ctx, statement); err != nil {
		t.Fatalf("run %q: %v", statement, err)
	}
}

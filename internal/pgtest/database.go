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
	return createDatabase(t, adminDSN(t), "")
}

func adminDSN(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("needs Postgres")
	}
	admin := os.Getenv(adminDSNVariable)
	if admin == "" {
		t.Fatal("pgtest.Main must run from TestMain")
	}
	return admin
}

func createDatabase(t *testing.T, admin, options string) string {
	t.Helper()
	name := newDatabaseName()
	runAdminStatement(t, admin, fmt.Sprintf("CREATE DATABASE %s%s", name, options))
	t.Cleanup(func() {
		runAdminStatement(t, admin, fmt.Sprintf("DROP DATABASE %s WITH (FORCE)", name))
	})
	dsn, err := databaseDSN(admin, name)
	if err != nil {
		t.Fatal(err)
	}
	return dsn
}

func newDatabaseName() string {
	return databaseNamePrefix + os.Getenv(ScopeVariable) + strings.ToLower(rand.Text())
}

func databaseDSN(admin, name string) (string, error) {
	dsn, err := url.Parse(admin)
	if err != nil {
		return "", fmt.Errorf("parse admin connection string: %w", err)
	}
	dsn.Path = name
	return dsn.String(), nil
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

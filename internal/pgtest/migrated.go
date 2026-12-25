package pgtest

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

const (
	templateVariable       = "MEET_FLOW_TEST_TEMPLATE"
	templateLockKey  int64 = 7_203_114_002
	buildingSuffix         = "_new"

	lockTemplate   = "SELECT pg_advisory_lock($1)"
	templateExists = "SELECT EXISTS (SELECT FROM pg_database WHERE datname = $1)"
)

// MigratedDatabase is Database with every schema version applied. The versions are applied once per
// test binary, to a template that each call copies, so a test pays for a copy instead of a migration.
func MigratedDatabase(t *testing.T) string {
	t.Helper()
	admin := adminDSN(t)
	template := os.Getenv(templateVariable)
	if err := ensureTemplate(context.WithoutCancel(t.Context()), admin, template); err != nil {
		t.Fatalf("prepare the migrated template: %v", err)
	}
	return createDatabase(t, admin, " TEMPLATE "+pgx.Identifier{template}.Sanitize())
}

func ensureTemplate(ctx context.Context, admin, template string) error {
	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		return fmt.Errorf("connect as admin: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	if _, err := conn.Exec(ctx, lockTemplate, templateLockKey); err != nil {
		return fmt.Errorf("lock: %w", err)
	}
	var exists bool
	if err := conn.QueryRow(ctx, templateExists, template).Scan(&exists); err != nil || exists {
		return err
	}
	building := pgx.Identifier{template + buildingSuffix}.Sanitize()
	if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+building+" WITH (FORCE)"); err != nil {
		return fmt.Errorf("drop an unfinished template: %w", err)
	}
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+building); err != nil {
		return fmt.Errorf("create: %w", err)
	}
	if err := migrate(ctx, admin, template+buildingSuffix); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, "ALTER DATABASE "+building+" RENAME TO "+pgx.Identifier{template}.Sanitize()); err != nil {
		return fmt.Errorf("publish: %w", err)
	}
	return nil
}

func migrate(ctx context.Context, admin, name string) error {
	dsn, err := databaseDSN(admin, name)
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open template: %w", err)
	}
	defer pool.Close()
	return postgres.Migrate(ctx, pool)
}

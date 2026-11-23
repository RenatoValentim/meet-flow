// Package postgres implements persistence on Postgres, including versioned schema changes.
package postgres

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"path"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	migrationDirectory       = "migrations"
	migrationLockKey   int64 = 7_203_114_001

	createVersionTable = `CREATE TABLE IF NOT EXISTS schema_migrations (
		version text PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`
	selectVersions = `SELECT version FROM schema_migrations`
	insertVersion  = `INSERT INTO schema_migrations (version) VALUES ($1)`
	acquireLock    = `SELECT pg_advisory_lock($1)`
	releaseLock    = `SELECT pg_advisory_unlock($1)`
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migrate applies, in file name order, every embedded schema version not yet recorded. Each version
// applies atomically, and concurrent callers wait for each other. It returns the first failure.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, acquireLock, migrationLockKey); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), releaseLock, migrationLockKey)
	}()

	if _, err := conn.Exec(ctx, createVersionTable); err != nil {
		return fmt.Errorf("create version table: %w", err)
	}
	applied, err := appliedVersions(ctx, conn)
	if err != nil {
		return err
	}
	return applyMissing(ctx, conn, applied)
}

func appliedVersions(ctx context.Context, conn *pgxpool.Conn) ([]string, error) {
	rows, err := conn.Query(ctx, selectVersions)
	if err != nil {
		return nil, fmt.Errorf("read versions: %w", err)
	}
	versions, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("read versions: %w", err)
	}
	return versions, nil
}

func applyMissing(ctx context.Context, conn *pgxpool.Conn, applied []string) error {
	entries, err := fs.ReadDir(migrationFiles, migrationDirectory)
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}
	available := make([]string, 0, len(entries))
	for _, entry := range entries {
		available = append(available, entry.Name())
	}
	for _, version := range missingVersions(available, applied) {
		if err := applyVersion(ctx, conn, version); err != nil {
			return fmt.Errorf("apply %s: %w", version, err)
		}
	}
	return nil
}

func applyVersion(ctx context.Context, conn *pgxpool.Conn, version string) error {
	statements, err := migrationFiles.ReadFile(path.Join(migrationDirectory, version))
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, string(statements)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, insertVersion, version)
		return err
	})
}

package pgtest

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
)

// ServerVariable names the environment variable that provides an existing Postgres server.
const ServerVariable = adminDSNVariable

// ScopeVariable names the environment variable that groups the databases of one run, so that a
// run sharing a server removes only its own databases.
const ScopeVariable = "MEET_FLOW_TEST_DATABASE_SCOPE"

// StartServer returns the connection string of the provided server, or starts the disposable
// container of this test run and returns its connection string.
func StartServer(ctx context.Context) (string, error) {
	if provided := os.Getenv(ServerVariable); provided != "" {
		return provided, nil
	}
	return startContainer(ctx)
}

// DropTestDatabases removes the databases that Database created on the server at dsn under the
// current ScopeVariable. It returns an error when no scope is set, so it can never remove the
// databases of another run.
func DropTestDatabases(ctx context.Context, dsn string) error {
	scope := os.Getenv(ScopeVariable)
	if scope == "" {
		return errors.New("drop test databases: no database scope is set")
	}
	return dropDatabasesWithPrefix(ctx, dsn, databaseNamePrefix+scope)
}

func dropDatabasesWithPrefix(ctx context.Context, dsn, prefix string) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect as admin: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	rows, err := conn.Query(ctx, "SELECT datname FROM pg_database WHERE starts_with(datname, $1)", prefix)
	if err != nil {
		return fmt.Errorf("list databases: %w", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("read databases: %w", err)
	}
	for _, name := range names {
		statement := fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", pgx.Identifier{name}.Sanitize())
		if _, err := conn.Exec(ctx, statement); err != nil {
			return fmt.Errorf("drop database %s: %w", name, err)
		}
	}
	return nil
}

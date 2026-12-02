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

// DropTestDatabases removes the databases that Database created and the logins that MemberLogin
// created on the server at dsn under the current ScopeVariable. It returns an error when no scope
// is set, so it can never remove those of another run.
func DropTestDatabases(ctx context.Context, dsn string) error {
	scope := os.Getenv(ScopeVariable)
	if scope == "" {
		return errors.New("drop test databases: no database scope is set")
	}
	if err := dropDatabasesWithPrefix(ctx, dsn, databaseNamePrefix+scope); err != nil {
		return err
	}
	return dropNamed(ctx, dsn, listLoginsWithPrefix, dropLogin, databaseNamePrefix+scope)
}

const (
	listDatabasesWithPrefix = "SELECT datname FROM pg_database WHERE starts_with(datname, $1)"
	dropDatabase            = "DROP DATABASE IF EXISTS %s WITH (FORCE)"
	listLoginsWithPrefix    = "SELECT rolname FROM pg_roles WHERE starts_with(rolname, $1)"
	dropLogin               = "DROP ROLE IF EXISTS %s"
)

func dropDatabasesWithPrefix(ctx context.Context, dsn, prefix string) error {
	return dropNamed(ctx, dsn, listDatabasesWithPrefix, dropDatabase, prefix)
}

func dropNamed(ctx context.Context, dsn, list, drop, prefix string) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect as admin: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	rows, err := conn.Query(ctx, list, prefix)
	if err != nil {
		return fmt.Errorf("list names: %w", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("read names: %w", err)
	}
	for _, name := range names {
		if _, err := conn.Exec(ctx, fmt.Sprintf(drop, pgx.Identifier{name}.Sanitize())); err != nil {
			return fmt.Errorf("drop %s: %w", name, err)
		}
	}
	return nil
}

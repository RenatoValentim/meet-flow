package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/RenatoValentim/meet-flow/internal/pgtest"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

func TestIntegrationRestrictedConnectionAcceptsTheApplicationRole(t *testing.T) {
	ctx := context.Background()
	database := newRestrictedDatabase(ctx, t)

	if err := postgres.RequireRestrictedConnection(ctx, database.restricted); err != nil {
		t.Fatalf("error = %v", err)
	}
}

func TestIntegrationRestrictedConnectionRefusesTheSchemaOwner(t *testing.T) {
	ctx := context.Background()
	database := newRestrictedDatabase(ctx, t)

	err := postgres.RequireRestrictedConnection(ctx, database.owner)

	if !errors.Is(err, postgres.ErrConnectionNotRestricted) {
		t.Fatalf("error = %v", err)
	}
}

func TestIntegrationRestrictedConnectionRefusesElevatedRoles(t *testing.T) {
	cases := map[string]string{
		"bypasses row level security": "ALTER ROLE %s BYPASSRLS",
		"creates roles":               "ALTER ROLE %s CREATEROLE",
		"creates databases":           "ALTER ROLE %s CREATEDB",
		"owns a table":                "ALTER TABLE memberships OWNER TO %s",
		"creates in the schema":       "GRANT CREATE ON SCHEMA public TO %s",
	}
	for name, elevate := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			dsn := pgtest.Database(t)
			owner, err := pgxpool.New(ctx, dsn)
			if err != nil {
				t.Fatalf("open owner pool: %v", err)
			}
			t.Cleanup(owner.Close)
			if err := postgres.Migrate(ctx, owner); err != nil {
				t.Fatalf("migrate: %v", err)
			}
			group := "elevated_" + strings.ReplaceAll(uuid.NewString(), "-", "")
			if _, err := owner.Exec(ctx, fmt.Sprintf("CREATE ROLE %s NOLOGIN", group)); err != nil {
				t.Fatalf("create group: %v", err)
			}
			t.Cleanup(func() {
				cleanup := fmt.Sprintf("REASSIGN OWNED BY %[1]s TO CURRENT_USER; DROP OWNED BY %[1]s; DROP ROLE %[1]s", group)
				if _, err := owner.Exec(context.Background(), cleanup); err != nil {
					t.Errorf("drop group: %v", err)
				}
			})
			if _, err := owner.Exec(ctx, fmt.Sprintf(elevate, group)); err != nil {
				t.Fatalf("elevate group: %v", err)
			}
			member, err := pgxpool.New(ctx, pgtest.MemberLogin(t, dsn, group))
			if err != nil {
				t.Fatalf("open member pool: %v", err)
			}
			t.Cleanup(member.Close)

			if err := postgres.RequireRestrictedConnection(ctx, member); !errors.Is(err, postgres.ErrConnectionNotRestricted) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestIntegrationRestrictedConnectionReportsAnUnavailableDatabase(t *testing.T) {
	database := newRestrictedDatabase(context.Background(), t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := postgres.RequireRestrictedConnection(ctx, database.restricted)

	if err == nil || errors.Is(err, postgres.ErrConnectionNotRestricted) {
		t.Fatalf("error = %v", err)
	}
}

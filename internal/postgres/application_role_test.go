package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/RenatoValentim/meet-flow/internal/pgtest"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

const insufficientPrivilege = "42501"

type restrictedDatabase struct {
	owner      *pgxpool.Pool
	restricted *pgxpool.Pool
}

func newRestrictedDatabase(ctx context.Context, t *testing.T) restrictedDatabase {
	t.Helper()
	dsn := pgtest.Database(t)
	owner, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open owner pool: %v", err)
	}
	t.Cleanup(owner.Close)
	if err := postgres.Migrate(ctx, owner); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	restricted, err := pgxpool.New(ctx, pgtest.MemberLogin(t, dsn, postgres.ApplicationRole))
	if err != nil {
		t.Fatalf("open restricted pool: %v", err)
	}
	t.Cleanup(restricted.Close)
	return restrictedDatabase{owner: owner, restricted: restricted}
}

func TestIntegrationApplicationRoleCannotTamperWithAuditRecords(t *testing.T) {
	ctx := context.Background()
	database := newRestrictedDatabase(ctx, t)

	statements := map[string]string{
		"update":           `UPDATE audit_records SET action = action`,
		"delete":           `DELETE FROM audit_records`,
		"truncate":         `TRUNCATE audit_records`,
		"disable triggers": `ALTER TABLE audit_records DISABLE TRIGGER USER`,
		"drop trigger":     `DROP TRIGGER audit_records_append_only ON audit_records`,
		"drop table":       `DROP TABLE audit_records`,
	}
	for name, statement := range statements {
		t.Run(name, func(t *testing.T) {
			_, err := database.restricted.Exec(ctx, statement)
			var failure *pgconn.PgError
			if !errors.As(err, &failure) || failure.Code != insufficientPrivilege {
				t.Fatalf("%s: error = %v, want a permission failure", statement, err)
			}
		})
	}
}

func TestIntegrationApplicationRoleHoldsOnlyTheTablePrivilegesItNeeds(t *testing.T) {
	ctx := context.Background()
	database := newRestrictedDatabase(ctx, t)
	cases := []struct {
		table, privilege string
		want             bool
	}{
		{"audit_records", "SELECT", true},
		{"audit_records", "INSERT", true},
		{"audit_records", "UPDATE", false},
		{"audit_records", "DELETE", false},
		{"audit_records", "TRUNCATE", false},
		{"memberships", "SELECT", true},
		{"memberships", "INSERT", true},
		{"memberships", "DELETE", false},
		{"organizations", "SELECT", true},
		{"organizations", "UPDATE", true},
		{"organizations", "DELETE", false},
		{"invitations", "UPDATE", true},
		{"invitations", "DELETE", false},
		{"users", "SELECT", true},
		{"users", "INSERT", true},
		{"users", "UPDATE", false},
		{"users", "DELETE", false},
		{"platform_admins", "SELECT", true},
		{"platform_admins", "INSERT", true},
		{"platform_admins", "DELETE", false},
		{"sessions", "DELETE", true},
		{"login_attempts", "DELETE", true},
		{"attempt_events", "INSERT", true},
		{"attempt_events", "DELETE", false},
		{"schema_migrations", "SELECT", false},
		{"schema_migrations", "INSERT", false},
	}
	for _, c := range cases {
		var held bool
		err := database.restricted.QueryRow(ctx, `SELECT has_table_privilege(current_user, $1, $2)`,
			c.table, c.privilege).Scan(&held)
		if err != nil {
			t.Fatalf("%s %s: %v", c.privilege, c.table, err)
		}
		if held != c.want {
			t.Errorf("%s on %s: held = %v, want %v", c.privilege, c.table, held, c.want)
		}
	}
}

func TestIntegrationApplicationRoleNeverChangesAUsersEmailOrIdentifier(t *testing.T) {
	ctx := context.Background()
	database := newRestrictedDatabase(ctx, t)

	for _, statement := range []string{`UPDATE users SET email = 'x@exemplo.example'`, `UPDATE users SET id = gen_random_uuid()`} {
		_, err := database.restricted.Exec(ctx, statement)
		var failure *pgconn.PgError
		if !errors.As(err, &failure) || failure.Code != insufficientPrivilege {
			t.Errorf("%s: error = %v", statement, err)
		}
	}
	for _, statement := range []string{`UPDATE users SET last_accepted_second_factor_step = 1`, `UPDATE users SET password_hash = 'x'`} {
		if _, err := database.restricted.Exec(ctx, statement); err != nil {
			t.Errorf("%s: %v", statement, err)
		}
	}
}

func TestIntegrationApplicationRoleCannotChangeTheSchema(t *testing.T) {
	ctx := context.Background()
	database := newRestrictedDatabase(ctx, t)

	_, err := database.restricted.Exec(ctx, `CREATE TABLE injected (id int)`)

	var failure *pgconn.PgError
	if !errors.As(err, &failure) || failure.Code != insufficientPrivilege {
		t.Fatalf("error = %v, want a permission failure", err)
	}
}

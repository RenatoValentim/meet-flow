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

func roleExists(ctx context.Context, t *testing.T, conn *pgx.Conn, name string) bool {
	t.Helper()
	var exists bool
	err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)", name).Scan(&exists)
	if err != nil {
		t.Fatalf("look up role: %v", err)
	}
	return exists
}

func newGroupRole(ctx context.Context, t *testing.T, admin *pgx.Conn) string {
	t.Helper()
	group := "group_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, fmt.Sprintf("CREATE ROLE %s NOLOGIN", group)); err != nil {
		t.Fatalf("create group: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), fmt.Sprintf("DROP ROLE IF EXISTS %s", group))
	})
	return group
}

func TestIntegrationMemberLoginHoldsOnlyTheGroupPrivileges(t *testing.T) {
	if testing.Short() {
		t.Skip("needs Postgres")
	}
	ctx := context.Background()
	admin := connect(ctx, t, os.Getenv(pgtest.ServerVariable))
	group := newGroupRole(ctx, t, admin)
	dsn := pgtest.Database(t)
	owner := connect(ctx, t, dsn)
	for _, statement := range []string{
		"CREATE TABLE granted (id int)",
		"CREATE TABLE withheld (id int)",
		fmt.Sprintf("GRANT SELECT ON granted TO %s", group),
	} {
		if _, err := owner.Exec(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	member := connect(ctx, t, pgtest.MemberLogin(t, dsn, group))

	if _, err := member.Exec(ctx, "SELECT * FROM granted"); err != nil {
		t.Errorf("read a granted table: %v", err)
	}
	if _, err := member.Exec(ctx, "INSERT INTO granted VALUES (1)"); err == nil {
		t.Error("wrote to a table granted only for reading")
	}
	if _, err := member.Exec(ctx, "SELECT * FROM withheld"); err == nil {
		t.Error("read a table the group was not granted")
	}
}

func TestIntegrationDropTestDatabasesRemovesTheLoginsOfThisRun(t *testing.T) {
	if testing.Short() {
		t.Skip("needs Postgres")
	}
	ctx := context.Background()
	admin := os.Getenv(pgtest.ServerVariable)
	conn := connect(ctx, t, admin)
	group := newGroupRole(ctx, t, conn)
	unique := strings.ReplaceAll(uuid.NewString(), "-", "")
	scope := "s" + unique + "_"
	inScope, otherRun := "test_"+scope+"login", "test_other"+unique
	for _, name := range []string{inScope, otherRun} {
		if _, err := conn.Exec(ctx, fmt.Sprintf("CREATE ROLE %s LOGIN IN ROLE %s", name, group)); err != nil {
			t.Fatalf("create role: %v", err)
		}
		t.Cleanup(func() {
			_, _ = conn.Exec(context.Background(), fmt.Sprintf("DROP ROLE IF EXISTS %s", name))
		})
	}
	t.Setenv(pgtest.ScopeVariable, scope)

	if err := pgtest.DropTestDatabases(ctx, admin); err != nil {
		t.Fatalf("drop test databases: %v", err)
	}

	if roleExists(ctx, t, conn, inScope) {
		t.Error("the login of this run still exists")
	}
	if !roleExists(ctx, t, conn, otherRun) {
		t.Error("a login of another run was dropped")
	}
}

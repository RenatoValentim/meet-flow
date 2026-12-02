package pgtest

import (
	"crypto/rand"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// MemberLogin creates a login role that belongs to group, on the server of the Database connection
// string dsn, drops it when t ends, and returns dsn rewritten to connect as that role. A test calls
// it at most once per Database.
func MemberLogin(t *testing.T, dsn, group string) string {
	t.Helper()
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse connection string: %v", err)
	}
	name := strings.TrimPrefix(parsed.Path, "/")
	role := pgx.Identifier{name}.Sanitize()
	password := strings.ToLower(rand.Text())
	runAdminStatement(t, dsn, fmt.Sprintf("CREATE ROLE %s LOGIN PASSWORD '%s' IN ROLE %s",
		role, password, pgx.Identifier{group}.Sanitize()))
	t.Cleanup(func() {
		runAdminStatement(t, dsn, fmt.Sprintf("DROP ROLE IF EXISTS %s", role))
	})
	parsed.User = url.UserPassword(name, password)
	return parsed.String()
}

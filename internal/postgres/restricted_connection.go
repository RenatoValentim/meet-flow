package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

const selectElevatedConnection = `SELECT
	EXISTS (SELECT 1 FROM pg_roles r WHERE pg_has_role(current_user, r.oid, 'MEMBER')
		AND (r.rolsuper OR r.rolbypassrls OR r.rolcreaterole OR r.rolcreatedb))
	OR has_schema_privilege(current_user, 'public', 'CREATE')
	OR EXISTS (SELECT 1 FROM pg_class c WHERE c.relnamespace = 'public'::regnamespace
		AND pg_has_role(current_user, c.relowner, 'MEMBER'))`

// ErrConnectionNotRestricted means the connection could bypass Row-Level Security or change the schema.
var ErrConnectionNotRestricted = errors.New("the database connection is not restricted")

// RequireRestrictedConnection returns ErrConnectionNotRestricted when the role of pool, directly or
// through a role it belongs to, is a superuser, bypasses Row-Level Security, creates roles or
// databases, owns a table, or can create objects in the schema.
func RequireRestrictedConnection(ctx context.Context, pool *pgxpool.Pool) error {
	var elevated bool
	if err := pool.QueryRow(ctx, selectElevatedConnection).Scan(&elevated); err != nil {
		return fmt.Errorf("check database role: %w", err)
	}
	if elevated {
		return ErrConnectionNotRestricted
	}
	return nil
}

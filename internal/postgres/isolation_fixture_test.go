package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	rowSecurityViolation = "42501"
	activeOrganization   = "meet_flow.active_organization"
	actingUser           = "meet_flow.acting_user"
	platformScope        = "meet_flow.platform_scope"

	seedOrganization = `INSERT INTO organizations (id, name, time_zone, contact_email, status, created_at)
		VALUES ($1, 'Organization', 'UTC', 'contact@exemplo.example', 'active', $2)`
	seedUser = `INSERT INTO users (id, email, password_hash, sealed_second_factor_secret)
		VALUES ($1, $2, 'hash', 'sealed')`
	seedMembership = `INSERT INTO memberships (id, user_id, organization_id, name, job_title, status, created_at)
		VALUES ($1, $2, $3, 'Person', 'Title', 'active', $4)`
	seedInvitation = `INSERT INTO invitations
		(id, organization_id, email, role, token_hash, user_id, invited_by, created_at, expires_at)
		VALUES ($1, $2, $3, 'organization_admin', $4, $5, $6, $7, $7)`
	seedAuditRecord = `INSERT INTO audit_records (id, actor_user_id, action, organization_id, occurred_at)
		VALUES ($1, $2, 'organization_created', $3, $4)`
	seedDepartment = `INSERT INTO departments (id, organization_id, name, code, created_at)
		VALUES ($1, $2, 'Department', '', $3)`
	seedAssignment = `INSERT INTO department_assignments (id, membership_id, department_id, role, created_at)
		VALUES ($1, $2, $3, 'collaborator', $4)`
	seedHold        = `INSERT INTO admin_recovery_holds (token_hash, membership_id, until) VALUES ($1, $2, $3)`
	seedAppointment = `INSERT INTO admin_appointments (token_hash, organization_id, email, requested_by, expires_at)
		VALUES ($1, $2, 'nova@exemplo.example', $3, $4)`
)

func organizationOwnedTables() []string {
	return []string{"organizations", "memberships", "invitations", "audit_records", "departments", "department_assignments", "admin_recovery_holds", "admin_appointments"}
}

type tenant struct {
	organization, user, membership, department string
}

type isolationFixture struct {
	database restrictedDatabase
	first    tenant
	second   tenant
}

func newIsolationFixture(ctx context.Context, t *testing.T) isolationFixture {
	t.Helper()
	f := isolationFixture{database: newRestrictedDatabase(ctx, t)}
	f.first = f.seedTenant(ctx, t, 1)
	f.second = f.seedTenant(ctx, t, 2)
	return f
}

func requireExec(t *testing.T, _ pgconn.CommandTag, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
}

func (f isolationFixture) seedTenant(ctx context.Context, t *testing.T, seed byte) tenant {
	t.Helper()
	seeded := tenant{organization: uuid.NewString(), user: uuid.NewString(), membership: uuid.NewString(),
		department: uuid.NewString()}
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	email := fmt.Sprintf("person%d@exemplo.example", seed)
	owner := f.database.owner
	tag, err := owner.Exec(ctx, seedOrganization, seeded.organization, now)
	requireExec(t, tag, err)
	tag, err = owner.Exec(ctx, seedUser, seeded.user, email)
	requireExec(t, tag, err)
	tag, err = owner.Exec(ctx, seedMembership, seeded.membership, seeded.user, seeded.organization, now)
	requireExec(t, tag, err)
	tag, err = owner.Exec(ctx, seedInvitation, uuid.NewString(), seeded.organization, email, []byte{seed},
		uuid.NewString(), seeded.user, now)
	requireExec(t, tag, err)
	tag, err = owner.Exec(ctx, seedAuditRecord, uuid.NewString(), seeded.user, seeded.organization, now)
	requireExec(t, tag, err)
	tag, err = owner.Exec(ctx, seedDepartment, seeded.department, seeded.organization, now)
	requireExec(t, tag, err)
	tag, err = owner.Exec(ctx, seedAssignment, uuid.NewString(), seeded.membership, seeded.department, now)
	requireExec(t, tag, err)
	tag, err = owner.Exec(ctx, seedHold, []byte{seed, 1}, seeded.membership, now)
	requireExec(t, tag, err)
	tag, err = owner.Exec(ctx, seedAppointment, []byte{seed, 2}, seeded.organization, seeded.user, now)
	requireExec(t, tag, err)
	return seeded
}

func (f isolationFixture) inScope(ctx context.Context, t *testing.T, setting, value string, run func(tx pgx.Tx)) {
	t.Helper()
	tx, err := f.database.restricted.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if setting != "" {
		if _, err := tx.Exec(ctx, `SELECT set_config($1, $2, true)`, setting, value); err != nil {
			t.Fatalf("set scope: %v", err)
		}
	}
	run(tx)
}

func countIn(ctx context.Context, t *testing.T, tx pgx.Tx, table string) int {
	t.Helper()
	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&total); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return total
}

func requireRowSecurityRefusal(t *testing.T, name string, err error) {
	t.Helper()
	var failure *pgconn.PgError
	if !errors.As(err, &failure) || failure.Code != rowSecurityViolation {
		t.Errorf("%s: error = %v, want a Row-Level Security refusal", name, err)
	}
}

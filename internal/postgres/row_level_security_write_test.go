package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	insertForeignOrganization = `INSERT INTO organizations (id, name, time_zone, contact_email, status, created_at)
		VALUES ($1, 'New', 'UTC', 'c@exemplo.example', 'pending', $2)`
	insertForeignMembership = `INSERT INTO memberships (id, user_id, organization_id, name, job_title, status, created_at)
		VALUES ($1, $2, $3, 'P', 'T', 'active', $4)`
	insertForeignInvitation = `INSERT INTO invitations
		(id, organization_id, email, role, token_hash, user_id, invited_by, created_at, expires_at)
		VALUES ($1, $2, 'x@exemplo.example', 'organization_admin', 'x', $3, $4, $5, $5)`
	insertForeignAuditRecord = `INSERT INTO audit_records (id, actor_user_id, action, organization_id, occurred_at)
		VALUES ($1, $2, 'organization_created', $3, $4)`
	insertForeignDepartment = `INSERT INTO departments (id, organization_id, name, code, created_at)
		VALUES ($1, $2, 'Foreign', '', $3)`
	insertForeignAssignment = `INSERT INTO department_assignments (id, membership_id, department_id, role, created_at)
		VALUES ($1, $2, $3, 'collaborator', $4)`
)

func TestIntegrationAnActiveOrganizationCannotUpdateAnother(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	statements := map[string]string{
		"organization": `UPDATE organizations SET name = 'Changed' WHERE id = $1`,
		"invitation":   `UPDATE invitations SET revoked_at = now() WHERE organization_id = $1`,
		"department":   `UPDATE departments SET name = 'Changed' WHERE organization_id = $1`,
	}
	for name, statement := range statements {
		f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
			tag, err := tx.Exec(ctx, statement, f.second.organization)
			if err != nil || tag.RowsAffected() != 0 {
				t.Errorf("%s: %d rows changed, error %v", name, tag.RowsAffected(), err)
			}
		})
	}
}

func TestIntegrationAnActiveOrganizationCannotMoveItsInvitationToAnother(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, `UPDATE invitations SET organization_id = $1`, f.second.organization)
		requireRowSecurityRefusal(t, "invitation", err)
	})
}

func TestIntegrationAnActiveOrganizationCannotInsertForAnother(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	inserts := map[string]func(tx pgx.Tx) error{
		"organization": func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insertForeignOrganization, uuid.NewString(), now)
			return err
		},
		"membership": func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insertForeignMembership, uuid.NewString(), f.first.user, f.second.organization, now)
			return err
		},
		"invitation": func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insertForeignInvitation, uuid.NewString(), f.second.organization, uuid.NewString(),
				f.first.user, now)
			return err
		},
		"audit record": func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insertForeignAuditRecord, uuid.NewString(), f.first.user, f.second.organization, now)
			return err
		},
		"department": func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insertForeignDepartment, uuid.NewString(), f.second.organization, now)
			return err
		},
		"admin appointment": func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO admin_appointments (token_hash, organization_id, email, requested_by, expires_at)
				VALUES ('y', $1, 'z@exemplo.example', $2, $3)`, f.second.organization, f.first.user, now)
			return err
		},
		"admin recovery hold": func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO admin_recovery_holds (token_hash, membership_id, until) VALUES ('x', $1, $2)`,
				f.second.membership, now)
			return err
		},
		"department assignment": func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insertForeignAssignment, uuid.NewString(), f.first.membership, f.second.department, now)
			return err
		},
	}
	for name, insert := range inserts {
		f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
			requireRowSecurityRefusal(t, name, insert(tx))
		})
	}
}

func TestIntegrationAnActingUserCannotChangeOrganizationData(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	f.inScope(ctx, t, actingUser, f.first.user, func(tx pgx.Tx) {
		tag, err := tx.Exec(ctx, `UPDATE organizations SET name = 'Changed'`)
		if err != nil || tag.RowsAffected() != 0 {
			t.Errorf("%d organizations changed, error %v", tag.RowsAffected(), err)
		}
	})
	f.inScope(ctx, t, actingUser, f.first.user, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, insertForeignMembership, uuid.NewString(), f.first.user, f.first.organization, now)
		requireRowSecurityRefusal(t, "membership", err)
	})
}

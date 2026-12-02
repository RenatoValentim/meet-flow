package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	departmentNameIndex   = "departments_unique_name"
	selectOrganizationAdm = `SELECT EXISTS (SELECT 1 FROM memberships
		WHERE user_id = $1 AND status = 'active' AND organization_role = 'organization_admin'),
		EXISTS (SELECT 1 FROM users WHERE id = $1 AND sealed_second_factor_secret IS NOT NULL),
		EXISTS (SELECT 1 FROM admin_recovery_holds h JOIN memberships hm ON hm.id = h.membership_id
			WHERE hm.user_id = $1 AND h.cancelled_at IS NULL AND h.until > $2)`
	updateSettings = `UPDATE organizations SET name = $2, time_zone = $3 WHERE id = $1
		RETURNING id::text, name, time_zone, contact_email, status, created_at`
	insertDepartment  = `INSERT INTO departments (id, name, code, created_at) VALUES ($1, $2, $3, $4)`
	updateDepartment  = `UPDATE departments SET name = $2, code = $3 WHERE id = $1`
	selectDepartments = `SELECT id::text, name, code, status FROM departments ORDER BY name, id`
)

// IsOrganizationAdmin reports whether member holds an active Organization Admin Membership in
// member's Organization. It reads only within that Organization, and returns
// organizations.ErrAuthenticatorRequired for an Organization Admin who logs in with email codes and
// organizations.ErrAdminRecoveryHold for one whose powers are withheld at member.At.
func (s *Store) IsOrganizationAdmin(ctx context.Context, member organizations.Member) (bool, error) {
	var allowed, authenticator, held bool
	err := s.inScope(ctx, activeOrganizationScope(member.Organization), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectOrganizationAdm, string(member.User), member.At).Scan(&allowed, &authenticator, &held)
	})
	if err != nil {
		return false, fmt.Errorf("check organization admin: %w", err)
	}
	return adminStanding(allowed, authenticator, held)
}

func adminStanding(admin, authenticator, held bool) (bool, error) {
	switch {
	case admin && !authenticator:
		return false, organizations.ErrAuthenticatorRequired
	case admin && held:
		return false, organizations.ErrAdminRecoveryHold
	default:
		return admin, nil
	}
}

// ChangeSettings stores settings of Organization id with record in one transaction, within the
// scope of that Organization, and returns the changed Organization.
func (s *Store) ChangeSettings(
	ctx context.Context, id organizations.ID, settings organizations.Settings, record audit.Record,
) (organizations.Organization, error) {
	var changed organizations.Organization
	err := s.inScope(ctx, activeOrganizationScope(id), func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, updateSettings, string(id), settings.Name, settings.TimeZone).Scan(
			(*string)(&changed.ID), &changed.Name, &changed.TimeZone, (*string)(&changed.ContactEmail),
			(*string)(&changed.Status), &changed.CreatedAt)
		if err != nil {
			return err
		}
		return insertRecord(ctx, tx, record)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return organizations.Organization{}, organizations.ErrNotFound
	}
	if err != nil {
		return organizations.Organization{}, fmt.Errorf("change settings: %w", err)
	}
	return changed, nil
}

// CreateDepartment stores department in its Organization with record in one transaction. It
// returns organizations.ErrDepartmentNameTaken when the name is in use.
func (s *Store) CreateDepartment(ctx context.Context, department organizations.Department, record audit.Record) error {
	return s.saveDepartment(ctx, department, record, func(tx pgx.Tx) (pgconn.CommandTag, error) {
		return tx.Exec(ctx, insertDepartment, string(department.ID), department.Name, department.Code,
			record.OccurredAt)
	})
}

// ChangeDepartment stores the name and code of department with record in one transaction. It
// returns organizations.ErrDepartmentNotFound unless department is visible from its Organization,
// and organizations.ErrDepartmentNameTaken when the name is in use.
func (s *Store) ChangeDepartment(ctx context.Context, department organizations.Department, record audit.Record) error {
	return s.saveDepartment(ctx, department, record, func(tx pgx.Tx) (pgconn.CommandTag, error) {
		return tx.Exec(ctx, updateDepartment, string(department.ID), department.Name, department.Code)
	})
}

func (s *Store) saveDepartment(
	ctx context.Context, department organizations.Department, record audit.Record,
	write func(tx pgx.Tx) (pgconn.CommandTag, error),
) error {
	err := s.inScope(ctx, activeOrganizationScope(department.Organization), func(tx pgx.Tx) error {
		tag, err := write(tx)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return organizations.ErrDepartmentNotFound
		}
		return insertRecord(ctx, tx, record)
	})
	var failure *pgconn.PgError
	if errors.As(err, &failure) && failure.Code == uniqueViolation && failure.ConstraintName == departmentNameIndex {
		return organizations.ErrDepartmentNameTaken
	}
	if err != nil {
		return fmt.Errorf("save department: %w", err)
	}
	return nil
}

func insertRecord(ctx context.Context, tx pgx.Tx, record audit.Record) error {
	_, err := tx.Exec(ctx, insertAuditRecord, record.ID, string(record.Actor), string(record.Action),
		record.OrganizationID, record.OccurredAt)
	return err
}

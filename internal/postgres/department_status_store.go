package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	moveDepartmentStatus        = `UPDATE departments SET status = $2 WHERE id = $1 AND status <> $2`
	selectDepartmentSeen        = `SELECT EXISTS (SELECT 1 FROM departments WHERE id = $1)`
	endDepartmentPeople         = `DELETE FROM department_assignments WHERE department_id = $1`
	revokeDepartmentInvitations = `UPDATE invitations SET revoked_at = $2
		WHERE department_id = $1 AND consumed_at IS NULL AND revoked_at IS NULL`
)

// SetDepartmentStatus moves the Department to its status with record, within the scope of its
// Organization. Inactivating ends its Department Assignments and revokes its pending Invitations.
// It returns organizations.ErrDepartmentNotFound, organizations.ErrDepartmentStatusUnchanged, or
// organizations.ErrDepartmentNameTaken.
func (s *Store) SetDepartmentStatus(
	ctx context.Context, department organizations.Department, now time.Time, record audit.Record,
) error {
	err := s.inScope(ctx, activeOrganizationScope(department.Organization), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, moveDepartmentStatus, string(department.ID), string(department.Status))
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return unchangedDepartment(ctx, tx, department.ID)
		}
		if department.Status == organizations.DepartmentInactive {
			if err := emptyDepartment(ctx, tx, department.ID, now); err != nil {
				return err
			}
		}
		return insertRecord(ctx, tx, record)
	})
	var failure *pgconn.PgError
	if errors.As(err, &failure) && failure.Code == uniqueViolation && failure.ConstraintName == departmentNameIndex {
		return organizations.ErrDepartmentNameTaken
	}
	if err != nil {
		return fmt.Errorf("set department status: %w", err)
	}
	return nil
}

func unchangedDepartment(ctx context.Context, tx pgx.Tx, department organizations.DepartmentID) error {
	var seen bool
	if err := tx.QueryRow(ctx, selectDepartmentSeen, string(department)).Scan(&seen); err != nil {
		return err
	}
	if !seen {
		return organizations.ErrDepartmentNotFound
	}
	return organizations.ErrDepartmentStatusUnchanged
}

func emptyDepartment(ctx context.Context, tx pgx.Tx, department organizations.DepartmentID, now time.Time) error {
	if _, err := tx.Exec(ctx, endDepartmentPeople, string(department)); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, revokeDepartmentInvitations, string(department), now)
	return err
}

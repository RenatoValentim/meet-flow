package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	saveAssignment = `INSERT INTO department_assignments (id, membership_id, department_id, role, created_at)
		SELECT $1, m.id, d.id, $4, $5 FROM memberships m JOIN departments d ON d.id = $3 AND d.status = 'active'
		WHERE m.id = $2 AND m.status <> 'ended'
		ON CONFLICT (membership_id, department_id) DO UPDATE SET role = EXCLUDED.role
		RETURNING (SELECT user_id::text FROM memberships WHERE id = $2)`
	selectAssignmentRole = `SELECT role FROM department_assignments WHERE department_id = $1 AND membership_id = $2`
	deleteAssignment     = `DELETE FROM department_assignments WHERE department_id = $1 AND membership_id = $2`
)

// SaveAssignment places or moves an open Membership in a Department with record, within the scope of
// organization, and returns the Membership's User. It returns directory.ErrMembershipNotFound when
// the Membership or Department is not visible from there.
func (s *Store) SaveAssignment(
	ctx context.Context, organization organizations.ID, assignment directory.Assignment, record audit.Record,
) (identity.UserID, error) {
	var user identity.UserID
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, saveAssignment, assignment.ID, string(assignment.Membership),
			string(assignment.Department), string(assignment.Role), record.OccurredAt).Scan((*string)(&user))
		if errors.Is(err, pgx.ErrNoRows) {
			return directory.ErrMembershipNotFound
		}
		if err != nil {
			return auditorFailure(err)
		}
		return insertRecord(ctx, tx, record)
	})
	if err != nil {
		return "", fmt.Errorf("save assignment: %w", err)
	}
	return user, nil
}

// AssignmentRole returns the role of membership in department, within the scope of organization, or
// directory.ErrAssignmentNotFound.
func (s *Store) AssignmentRole(
	ctx context.Context, organization organizations.ID, department organizations.DepartmentID, membership directory.MembershipID,
) (directory.Role, error) {
	var role directory.Role
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectAssignmentRole, string(department), string(membership)).Scan((*string)(&role))
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", directory.ErrAssignmentNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read assignment role: %w", err)
	}
	return role, nil
}

// RemoveAssignment removes the Department Assignment with record, within the scope of organization.
// It returns directory.ErrAssignmentNotFound when there is none.
func (s *Store) RemoveAssignment(
	ctx context.Context, organization organizations.ID, assignment directory.Assignment, record audit.Record,
) error {
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, deleteAssignment, string(assignment.Department), string(assignment.Membership))
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return directory.ErrAssignmentNotFound
		}
		return insertRecord(ctx, tx, record)
	})
	if err != nil {
		return fmt.Errorf("remove assignment: %w", err)
	}
	return nil
}

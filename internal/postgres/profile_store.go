package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	selectOwnMembership  = `SELECT name, job_title FROM memberships WHERE user_id = $1 AND status = 'active'`
	selectOwnDepartments = `SELECT d.id::text, d.name, a.role FROM department_assignments a
		JOIN memberships m ON m.id = a.membership_id JOIN departments d ON d.id = a.department_id
		WHERE m.user_id = $1 AND m.status = 'active' ORDER BY d.name, d.id`
)

// Profile returns member's active Membership and its Departments, reading only within member's
// Organization.
func (s *Store) Profile(ctx context.Context, member organizations.Member) (directory.Profile, error) {
	var profile directory.Profile
	err := s.inScope(ctx, activeOrganizationScope(member.Organization), func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, selectOwnMembership, string(member.User)).Scan(&profile.Name, &profile.JobTitle); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, selectOwnDepartments, string(member.User))
		if err != nil {
			return err
		}
		profile.Departments, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (directory.ProfileDepartment, error) {
			var department directory.ProfileDepartment
			err := row.Scan((*string)(&department.ID), &department.Name, (*string)(&department.Role))
			return department, err
		})
		return err
	})
	if err != nil {
		return directory.Profile{}, fmt.Errorf("read profile: %w", err)
	}
	return profile, nil
}

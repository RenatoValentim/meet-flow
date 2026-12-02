package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	selectDepartmentPeople = `SELECT m.id::text, m.name, m.job_title, a.role FROM department_assignments a
		JOIN memberships m ON m.id = a.membership_id
		WHERE a.department_id = $1 AND m.status <> 'ended' ORDER BY m.name, m.id`
	selectDepartmentManagers = `SELECT d.name, COALESCE(array_agg(u.email) FILTER (WHERE u.email IS NOT NULL), '{}')
		FROM departments d
		LEFT JOIN department_assignments a ON a.department_id = d.id AND a.role = 'department_manager'
		LEFT JOIN memberships m ON m.id = a.membership_id AND m.status = 'active'
		LEFT JOIN users u ON u.id = m.user_id
		WHERE d.id = $1 GROUP BY d.name`
)

// DepartmentPeople returns the open Memberships placed in department ordered by name, within the
// scope of organization.
func (s *Store) DepartmentPeople(
	ctx context.Context, organization organizations.ID, department organizations.DepartmentID,
) ([]directory.Person, error) {
	var people []directory.Person
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectDepartmentPeople, string(department))
		if err != nil {
			return err
		}
		people, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (directory.Person, error) {
			var p directory.Person
			err := row.Scan((*string)(&p.Membership), &p.Name, &p.JobTitle, (*string)(&p.Role))
			return p, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list department people: %w", err)
	}
	return people, nil
}

// ManagerNotice returns the name of department and the emails of its active Department Managers,
// within the scope of organization.
func (s *Store) ManagerNotice(
	ctx context.Context, organization organizations.ID, department organizations.DepartmentID,
) (directory.ManagerNotice, error) {
	var notice directory.ManagerNotice
	var emails []string
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectDepartmentManagers, string(department)).Scan(&notice.Department, &emails)
	})
	if err != nil {
		return directory.ManagerNotice{}, fmt.Errorf("read department managers: %w", err)
	}
	for _, email := range emails {
		notice.Managers = append(notice.Managers, identity.Email(email))
	}
	return notice, nil
}

package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	selectActorAdmin = `SELECT EXISTS (SELECT 1 FROM memberships
		WHERE user_id = $1 AND status = 'active' AND organization_role = 'organization_admin')`
	selectActorDepartments = `SELECT a.department_id::text, a.role FROM department_assignments a
		JOIN memberships m ON m.id = a.membership_id WHERE m.user_id = $1 AND m.status = 'active'`
)

// ActorOf returns the Organization role and Department roles of member's active Membership, reading
// only within member's Organization.
func (s *Store) ActorOf(ctx context.Context, member organizations.Member) (directory.Actor, error) {
	actor := directory.Actor{Departments: map[organizations.DepartmentID]directory.Role{}}
	err := s.inScope(ctx, activeOrganizationScope(member.Organization), func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, selectActorAdmin, string(member.User)).Scan(&actor.OrganizationAdmin); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, selectActorDepartments, string(member.User))
		if err != nil {
			return err
		}
		placed, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (directory.ProfileDepartment, error) {
			var department directory.ProfileDepartment
			err := row.Scan((*string)(&department.ID), (*string)(&department.Role))
			return department, err
		})
		for _, department := range placed {
			actor.Departments[department.ID] = department.Role
		}
		return err
	})
	if err != nil {
		return directory.Actor{}, fmt.Errorf("read actor: %w", err)
	}
	return actor, nil
}

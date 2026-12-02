package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	selectActorRole = `SELECT COALESCE(m.organization_role, ''), u.sealed_second_factor_secret IS NOT NULL,
			EXISTS (SELECT 1 FROM admin_recovery_holds h WHERE h.membership_id = m.id AND h.cancelled_at IS NULL AND h.until > $2)
		FROM memberships m JOIN users u ON u.id = m.user_id WHERE m.status = 'active' AND m.user_id = $1`
	selectActorDepartments = `SELECT a.department_id::text, a.role FROM department_assignments a
		JOIN memberships m ON m.id = a.membership_id WHERE m.user_id = $1 AND m.status = 'active'`
)

// ActorOf returns the Organization role and Department roles of member's active Membership, reading
// only within member's Organization.
func (s *Store) ActorOf(ctx context.Context, member organizations.Member) (directory.Actor, error) {
	actor := directory.Actor{Departments: map[organizations.DepartmentID]directory.Role{}}
	err := s.inScope(ctx, activeOrganizationScope(member.Organization), func(tx pgx.Tx) error {
		var role string
		var authenticator, held bool
		err := tx.QueryRow(ctx, selectActorRole, string(member.User), member.At).Scan(&role, &authenticator, &held)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		admin, err := adminStanding(role == string(directory.RoleOrganizationAdmin), authenticator, held)
		if err != nil {
			return err
		}
		actor.OrganizationAdmin = admin
		actor.OrganizationAuditor = role == string(directory.RoleOrganizationAuditor)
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

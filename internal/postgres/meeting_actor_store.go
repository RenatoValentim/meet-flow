package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const selectMeetingMembership = `SELECT m.id::text, COALESCE(m.organization_role, '') = $2 FROM memberships m
	WHERE m.status = 'active' AND m.user_id = $1`

// MeetingActor returns the active Membership of member's User, whether it is an Organization Auditor,
// and its current Department roles, reading only within member's Organization. A User without an
// active Membership there gets an Actor that holds nothing.
func (s *Store) MeetingActor(ctx context.Context, member organizations.Member) (meetings.Actor, error) {
	actor := meetings.Actor{Departments: map[organizations.DepartmentID]directory.Role{}}
	err := s.inScope(ctx, activeOrganizationScope(member.Organization), func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, selectMeetingMembership, string(member.User), string(directory.RoleOrganizationAuditor)).
			Scan((*string)(&actor.Membership), &actor.OrganizationAuditor)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return readDepartmentRoles(ctx, tx, member, actor.Departments)
	})
	if err != nil {
		return meetings.Actor{}, fmt.Errorf("read meeting actor: %w", err)
	}
	return actor, nil
}

func readDepartmentRoles(
	ctx context.Context, tx pgx.Tx, member organizations.Member, roles map[organizations.DepartmentID]directory.Role,
) error {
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
		roles[department.ID] = department.Role
	}
	return err
}

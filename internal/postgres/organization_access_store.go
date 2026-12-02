package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	selectUsableOrganizations = `SELECT organization_id::text, name FROM usable_memberships
		WHERE user_id = $1 ORDER BY name, organization_id`
	setActiveOrganization = `UPDATE sessions SET active_organization_id = $3
		WHERE token_hash = $1 AND user_id = $2 AND expires_at > $4
			AND EXISTS (SELECT 1 FROM usable_memberships WHERE user_id = $2 AND organization_id = $3)`
)

func actingUserScope(user identity.UserID) scope {
	return scope{setting: settingActingUser, value: string(user)}
}

// UsableOrganizations returns the Active Organizations where user holds an active Membership,
// ordered by name. It reads only within the scope of user.
func (s *Store) UsableOrganizations(ctx context.Context, user identity.UserID) ([]identity.OrganizationChoice, error) {
	var choices []identity.OrganizationChoice
	err := s.inScope(ctx, actingUserScope(user), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectUsableOrganizations, string(user))
		if err != nil {
			return err
		}
		choices, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (identity.OrganizationChoice, error) {
			var choice identity.OrganizationChoice
			err := row.Scan((*string)(&choice.ID), &choice.Name)
			return choice, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("select usable organizations: %w", err)
	}
	return choices, nil
}

// SetActiveOrganization makes organization the active one of the unexpired session with hash, and
// reports false unless the session belongs to user and user can work in organization.
func (s *Store) SetActiveOrganization(
	ctx context.Context, hash identity.TokenHash, user identity.UserID, organization identity.OrganizationID,
	now time.Time,
) (bool, error) {
	var chosen bool
	err := s.inScope(ctx, actingUserScope(user), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, setActiveOrganization, hash[:], string(user), string(organization), now)
		chosen = tag.RowsAffected() == 1
		return err
	})
	if err != nil {
		return false, fmt.Errorf("set active organization: %w", err)
	}
	return chosen, nil
}

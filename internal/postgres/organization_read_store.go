package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const selectOrganization = `SELECT id::text, name, time_zone, contact_email, status, created_at
	FROM organizations WHERE id = $1`

func activeOrganizationScope(active organizations.ID) scope {
	return scope{setting: settingActiveOrganization, value: string(active)}
}

// FindOrganization returns the Organization id as visible from the active Organization, or
// organizations.ErrNotFound.
func (s *Store) FindOrganization(ctx context.Context, active, id organizations.ID) (organizations.Organization, error) {
	var found organizations.Organization
	err := s.inScope(ctx, activeOrganizationScope(active), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectOrganization, string(id)).Scan((*string)(&found.ID), &found.Name,
			&found.TimeZone, (*string)(&found.ContactEmail), (*string)(&found.Status), &found.CreatedAt)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return organizations.Organization{}, organizations.ErrNotFound
	}
	if err != nil {
		return organizations.Organization{}, fmt.Errorf("select organization: %w", err)
	}
	return found, nil
}

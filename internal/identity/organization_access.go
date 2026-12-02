package identity

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// OrganizationID identifies the Organization a session works in.
type OrganizationID string

// OrganizationChoice is an Organization the User can work in.
type OrganizationChoice struct {
	ID   OrganizationID
	Name string
}

// OrganizationAccess tells which Organizations a User can work in.
type OrganizationAccess interface {
	// IsPlatformAdmin reports whether the User is a Platform Admin.
	IsPlatformAdmin(ctx context.Context, user UserID) (bool, error)
	// UsableOrganizations returns the Active Organizations where the User holds an active Membership,
	// ordered by name.
	UsableOrganizations(ctx context.Context, user UserID) ([]OrganizationChoice, error)
}

// ParseOrganizationID returns raw as an OrganizationID, or ErrNotFound unless it is a canonical
// identifier.
func ParseOrganizationID(raw string) (OrganizationID, error) {
	parsed, err := uuid.Parse(raw)
	if err != nil || parsed.String() != raw {
		return "", ErrNotFound
	}
	return OrganizationID(raw), nil
}

// UsableOrganizations returns the Organizations the User of session can choose.
func (s *Service) UsableOrganizations(ctx context.Context, session CurrentSession) ([]OrganizationChoice, error) {
	choices, err := s.Access.UsableOrganizations(ctx, session.UserID)
	if err != nil {
		return nil, fmt.Errorf("list usable organizations: %w", err)
	}
	return choices, nil
}

package organizations

import (
	"context"
	"fmt"
)

// OrganizationAdmins tells who administers an Organization.
type OrganizationAdmins interface {
	// IsOrganizationAdmin reports whether member holds an active Organization Admin Membership in
	// member's Organization.
	IsOrganizationAdmin(ctx context.Context, member Member) (bool, error)
}

// RequireOrganizationAdmin allows member to administer Organization id. It returns
// ErrActiveOrganizationRequired when member has no active Organization, ErrNotFound unless id is that
// Organization, and ErrOrganizationAdminRequired unless member is one of its Organization Admins.
func RequireOrganizationAdmin(ctx context.Context, admins OrganizationAdmins, member Member, id ID) error {
	if member.Organization == "" {
		return ErrActiveOrganizationRequired
	}
	if id != member.Organization {
		return ErrNotFound
	}
	allowed, err := admins.IsOrganizationAdmin(ctx, member)
	if err != nil {
		return fmt.Errorf("check organization admin: %w", err)
	}
	if !allowed {
		return ErrOrganizationAdminRequired
	}
	return nil
}

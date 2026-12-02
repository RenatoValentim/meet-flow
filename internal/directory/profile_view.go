package directory

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// ProfileDepartment is a Department where a Membership is placed, with its role there.
type ProfileDepartment struct {
	ID   organizations.DepartmentID
	Name string
	Role Role
}

// Profile is what a User sees of their own Membership in the active Organization.
type Profile struct {
	Name        string
	JobTitle    string
	Departments []ProfileDepartment
}

// ProfileReader reads a User's own Membership.
type ProfileReader interface {
	// Profile returns member's active Membership with its Departments ordered by name.
	Profile(ctx context.Context, member organizations.Member) (Profile, error)
}

// OwnProfile returns member's profile and Departments in Organization id. It returns
// organizations.ErrActiveOrganizationRequired, or organizations.ErrNotFound unless id is member's
// active Organization.
func (s *Service) OwnProfile(ctx context.Context, member organizations.Member, id organizations.ID) (Profile, error) {
	if member.Organization == "" {
		return Profile{}, organizations.ErrActiveOrganizationRequired
	}
	if id != member.Organization {
		return Profile{}, organizations.ErrNotFound
	}
	profile, err := s.Profiles.Profile(ctx, member)
	if err != nil {
		return Profile{}, fmt.Errorf("read profile: %w", err)
	}
	return profile, nil
}

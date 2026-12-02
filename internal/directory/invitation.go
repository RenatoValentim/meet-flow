package directory

import (
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const invitationLifetime = 7 * 24 * time.Hour

// InvitationID identifies an Invitation.
type InvitationID string

// Role is the role an Invitation grants: an Organization role, or a role in its Department.
type Role string

// RoleOrganizationAdmin administers an Organization's structure and people.
const RoleOrganizationAdmin Role = "organization_admin"

// RoleOrganizationAuditor reads across an Organization and its Audit Records and changes nothing.
const RoleOrganizationAuditor Role = "organization_auditor"

// RoleDepartmentManager manages the people and work of a Department.
const RoleDepartmentManager Role = "department_manager"

// RoleCollaborator takes part in the work of a Department.
const RoleCollaborator Role = "collaborator"

// RoleDepartmentReader reads a Department and changes nothing.
const RoleDepartmentReader Role = "department_reader"

// ParseDepartmentRole returns raw as a Department role, or ErrInvalidDepartmentRole.
func ParseDepartmentRole(raw string) (Role, error) {
	role := Role(raw)
	switch role {
	case RoleDepartmentManager, RoleCollaborator, RoleDepartmentReader:
		return role, nil
	default:
		return "", ErrInvalidDepartmentRole
	}
}

// NewInvitation is an Invitation ready to be stored. Only the hash of its token is kept.
type NewInvitation struct {
	ID             InvitationID
	OrganizationID organizations.ID
	DepartmentID   organizations.DepartmentID
	Email          identity.Email
	Role           Role
	TokenHash      identity.TokenHash
	UserID         identity.UserID
	InvitedBy      identity.UserID
	CreatedAt      time.Time
	ExpiresAt      time.Time
	Appointment    bool
}

// InvitationSent is the result of sending an Invitation.
type InvitationSent struct {
	ID        InvitationID
	ExpiresAt time.Time
}

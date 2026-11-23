package directory

import (
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const invitationLifetime = 7 * 24 * time.Hour

// InvitationID identifies an Invitation.
type InvitationID string

// Role is the Organization-level role an Invitation grants.
type Role string

// RoleOrganizationAdmin administers an Organization's structure and people.
const RoleOrganizationAdmin Role = "organization_admin"

// NewInvitation is an Invitation ready to be stored. Only the hash of its token is kept.
type NewInvitation struct {
	ID             InvitationID
	OrganizationID organizations.ID
	Email          identity.Email
	Role           Role
	TokenHash      identity.TokenHash
	UserID         identity.UserID
	InvitedBy      identity.UserID
	CreatedAt      time.Time
	ExpiresAt      time.Time
}

// InvitationSent is the result of sending an Invitation.
type InvitationSent struct {
	ID        InvitationID
	ExpiresAt time.Time
}

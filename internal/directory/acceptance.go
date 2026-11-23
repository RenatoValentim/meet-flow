package directory

import (
	"context"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// MembershipID identifies a Membership.
type MembershipID string

// NewUser is the login created when an Invitation is accepted.
type NewUser struct {
	ID                   identity.UserID
	Email                identity.Email
	PasswordHash         string
	SealedSecret         []byte
	LastSecondFactorStep int64
}

// NewMembership is the Membership created when an Invitation is accepted.
type NewMembership struct {
	ID       MembershipID
	Role     Role
	Name     string
	JobTitle string
}

// Acceptance is everything stored when an Invitation is accepted, in one transaction.
type Acceptance struct {
	InvitationID   InvitationID
	OrganizationID organizations.ID
	AcceptedAt     time.Time
	User           NewUser
	Membership     NewMembership
	Record         audit.Record
}

// InvitationAcceptor stores an acceptance.
type InvitationAcceptor interface {
	// AcceptInvitation atomically consumes the Invitation, creates the User and Membership, activates
	// the Organization, and stores the Audit Record. It returns identity.ErrNotFound when the
	// Invitation is no longer usable, ErrAccountExists, ErrPlatformAdminCannotHoldMembership, or
	// ErrOrganizationNotPending.
	AcceptInvitation(ctx context.Context, acceptance Acceptance) error
}

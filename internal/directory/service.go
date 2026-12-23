package directory

import (
	"context"
	"io"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Clock tells the current time.
type Clock interface {
	Now() time.Time
}

// PlatformAdminLookup tells who is a Platform Admin.
type PlatformAdminLookup interface {
	IsPlatformAdmin(ctx context.Context, user identity.UserID) (bool, error)
	IsPlatformAdminEmail(ctx context.Context, email identity.Email) (bool, error)
}

// InvitationMessage is the email that delivers an Invitation.
type InvitationMessage struct {
	To        identity.Email
	Link      string
	ExpiresAt time.Time
}

// Mailer delivers email.
type Mailer interface {
	SendInvitation(ctx context.Context, message InvitationMessage) error
	SendEmailCode(ctx context.Context, message EmailCodeMessage) error
	SendAssignmentNotice(ctx context.Context, message AssignmentNoticeMessage) error
}

// InvitationIssuer stores new Invitations.
type InvitationIssuer interface {
	// CreateFirstAdminInvitation atomically stores the Invitation and its Audit Record. It returns
	// ErrOrganizationNotFound, ErrOrganizationNotPending, or ErrInvitationStillValid.
	CreateFirstAdminInvitation(ctx context.Context, invitation NewInvitation, record audit.Record) error
	// RevokeInvitation ends an Invitation that was never delivered.
	RevokeInvitation(ctx context.Context, id InvitationID) error
}

// Dependencies are the collaborators of a Service.
type Dependencies struct {
	Clock      Clock
	Randomness io.Reader
	BaseURL    string
	Admins     PlatformAdminLookup
	Mailer     Mailer
	Issuer     InvitationIssuer
	Finder     InvitationFinder
	Limiter    AttemptLimiter
	Codes      EmailCodeStore
	Accounts   AccountLookup
	Hasher     identity.PasswordHasher
	Sealer     identity.SecretSealer
	Opener     identity.SecretOpener
	Stager     CredentialStager
	Acceptor   InvitationAcceptor
	Sessions   SessionStarter

	OrganizationAdmins organizations.OrganizationAdmins
	Members            MemberInvitations
	Logins             LoginFinder
	Actors             ActorReader
	Assignments        AssignmentStore
	Profiles           ProfileReader
	Roles              OrganizationRoles
	Lifecycle          MembershipLifecycle
	Holds              HoldCancellations
	Governance         Governance
	Notices            GovernanceMailer
}

// Service runs Invitation operations.
type Service struct {
	Dependencies
}

// NewService returns a Service that uses dependencies.
func NewService(dependencies Dependencies) *Service {
	return &Service{Dependencies: dependencies}
}

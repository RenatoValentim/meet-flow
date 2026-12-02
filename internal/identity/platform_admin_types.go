package identity

import (
	"context"
	"time"
)

// PlatformAdminInvitation invites a person to become a Platform Admin.
type PlatformAdminInvitation struct {
	Token     TokenHash
	Email     Email
	UserID    UserID
	InvitedBy UserID
	ExpiresAt time.Time
	RecordID  string
	At        time.Time
}

// PendingPlatformAdmin is a live Platform Admin invitation with what its person staged.
type PendingPlatformAdmin struct {
	Email          Email
	UserID         UserID
	StagedPassword string
	StagedSecret   []byte
}

// PlatformAdministration keeps Platform Admins and their invitations.
type PlatformAdministration interface {
	// CreatePlatformAdminInvitation stores it with its Audit Record. It returns ErrEmailInUse.
	CreatePlatformAdminInvitation(ctx context.Context, invitation PlatformAdminInvitation) error
	// FindPlatformAdminInvitation returns ErrNotFound unless the invitation is unused and unexpired.
	FindPlatformAdminInvitation(ctx context.Context, hash TokenHash, now time.Time) (PendingPlatformAdmin, error)
	StagePlatformAdmin(ctx context.Context, hash TokenHash, passwordHash string, sealed []byte) error
	// AcceptPlatformAdmin atomically consumes it, creates the User and Platform Admin, and stores the
	// Audit Record. It reports false when the invitation is no longer usable.
	AcceptPlatformAdmin(ctx context.Context, hash TokenHash, now time.Time, step int64, recordID string) (bool, error)
	PlatformAdmins(ctx context.Context) ([]PlatformAdminSummary, error)
}

// PlatformRecoveries keeps the authorizations Platform Admins give each other's recovery.
type PlatformRecoveries interface {
	// AuthorizePlatformRecovery lets target replace a lost second factor until until, with its Audit
	// Record. It reports false when target is not a Platform Admin.
	AuthorizePlatformRecovery(ctx context.Context, target, by UserID, until time.Time, recordID string, now time.Time) (bool, error)
	// PlatformRecoveryStanding reports whether user is a Platform Admin and, if so, whether another
	// Platform Admin authorized their recovery at now.
	PlatformRecoveryStanding(ctx context.Context, user UserID, now time.Time) (bool, bool, error)
}

package identity

import "time"

// PlatformAdminSummary names a Platform Admin.
type PlatformAdminSummary struct {
	UserID UserID
	Email  Email
}

// PlatformInvitationMessage invites a person to become a Platform Admin.
type PlatformInvitationMessage struct {
	To        Email
	Link      string
	ExpiresAt time.Time
}

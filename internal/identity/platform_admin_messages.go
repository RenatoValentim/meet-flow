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

// SecondFactorAlertMessage warns a User that their second factor was refused many times, so their
// password may be known to someone else.
type SecondFactorAlertMessage struct {
	To Email
}

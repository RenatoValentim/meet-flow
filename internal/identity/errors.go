// Package identity owns Users, their credentials and second factor, login, and sessions.
package identity

import "errors"

var (
	// ErrInvalidCredentials means the email and password do not identify a User who may log in.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrInvalidSecondFactorCode means the code was refused and the login attempt can be retried.
	ErrInvalidSecondFactorCode = errors.New("invalid second factor code")
	// ErrLoginAttemptEnded means the login attempt is unknown, expired, or out of tries.
	ErrLoginAttemptEnded = errors.New("login attempt ended")
	// ErrUnauthenticated means the request carries no session that is currently valid.
	ErrUnauthenticated = errors.New("unauthenticated")
	// ErrBusy means the server cannot take this work now and the caller should retry shortly.
	ErrBusy = errors.New("busy")
	// ErrPlatformAdminExists means the first Platform Admin was already created.
	ErrPlatformAdminExists = errors.New("a platform admin already exists")
	// ErrInvalidEmail means the value is not a single email address.
	ErrInvalidEmail = errors.New("invalid email")
	// ErrInvalidPassword means the password is outside the accepted length.
	ErrInvalidPassword = errors.New("invalid password")
	// ErrPasswordTooShort means the password has fewer than 8 characters. It also matches ErrInvalidPassword.
	ErrPasswordTooShort = errors.New("password too short")
	// ErrPasswordTooLong means the password has more than 128 characters. It also matches ErrInvalidPassword.
	ErrPasswordTooLong = errors.New("password too long")
	// ErrPasswordTooWellKnown means the password is common, leaked, or repetitive. It also matches
	// ErrInvalidPassword.
	ErrPasswordTooWellKnown = errors.New("password too well known")
	// ErrNotFound means a store holds no matching record.
	ErrNotFound = errors.New("not found")
	// ErrInvalidSecondFactor means the second factor is neither authenticator_app nor email_code.
	ErrInvalidSecondFactor = errors.New("invalid second factor")
	// ErrRecentSecondFactorRequired means the session's second factor is older than 15 minutes.
	ErrRecentSecondFactorRequired = errors.New("recent second factor required")
	// ErrNoPendingAuthenticator means no authenticator enrolment was started.
	ErrNoPendingAuthenticator = errors.New("no pending authenticator")
	// ErrRecoveryUnavailable means the recovery link is unknown, already used, expired, or out of tries.
	ErrRecoveryUnavailable = errors.New("recovery unavailable")
	// ErrAdminNeedsAuthenticator means an Organization Admin tried to move to email codes.
	ErrAdminNeedsAuthenticator = errors.New("an organization admin needs an authenticator app")
	// ErrPlatformAdminRequired means the actor is not a Platform Admin.
	ErrPlatformAdminRequired = errors.New("platform admin required")
	// ErrEmailInUse means the email already has a login or a pending Platform Admin invitation.
	ErrEmailInUse = errors.New("email in use")
	// ErrInvitationUnavailable means the invitation link is unknown, used, or expired.
	ErrInvitationUnavailable = errors.New("invitation unavailable")
	// ErrSelfAuthorization means a Platform Admin tried to authorize their own recovery.
	ErrSelfAuthorization = errors.New("a platform admin cannot authorize their own recovery")
	// ErrRecoveryAuthorizationRequired means another Platform Admin must authorize this recovery first.
	ErrRecoveryAuthorizationRequired = errors.New("recovery authorization required")
	// ErrPlatformAdminNotFound means no Platform Admin has that identifier.
	ErrPlatformAdminNotFound = errors.New("platform admin not found")
	// ErrUserNotFound means no User has that email.
	ErrUserNotFound = errors.New("user not found")
	// ErrSelfBlock means a Platform Admin tried to block themselves.
	ErrSelfBlock = errors.New("a platform admin cannot block themselves")
)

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
	// ErrNotFound means a store holds no matching record.
	ErrNotFound = errors.New("not found")
)

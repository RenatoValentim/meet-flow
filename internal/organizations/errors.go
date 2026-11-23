package organizations

import "errors"

var (
	// ErrPlatformAdminRequired means the actor is not a Platform Admin.
	ErrPlatformAdminRequired = errors.New("platform admin required")
	// ErrInvalidName means the Organization name is empty or longer than 120 characters.
	ErrInvalidName = errors.New("invalid organization name")
	// ErrInvalidTimeZone means the value is not the name of an IANA time zone.
	ErrInvalidTimeZone = errors.New("invalid time zone")
)

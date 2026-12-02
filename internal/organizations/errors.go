package organizations

import "errors"

var (
	// ErrPlatformAdminRequired means the actor is not a Platform Admin.
	ErrPlatformAdminRequired = errors.New("platform admin required")
	// ErrInvalidName means the Organization name is empty or longer than 120 characters.
	ErrInvalidName = errors.New("invalid organization name")
	// ErrInvalidTimeZone means the value is not the name of an IANA time zone.
	ErrInvalidTimeZone = errors.New("invalid time zone")
	// ErrNotFound means the Organization does not exist or is outside the caller's reach.
	ErrNotFound = errors.New("organization not found")
	// ErrActiveOrganizationRequired means the session has not chosen an Organization to work in.
	ErrActiveOrganizationRequired = errors.New("active organization required")
)

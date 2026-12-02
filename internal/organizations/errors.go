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
	// ErrOrganizationAdminRequired means the actor is not an Organization Admin of the active Organization.
	ErrOrganizationAdminRequired = errors.New("organization admin required")
	// ErrAuthenticatorRequired means an Organization Admin must enrol an authenticator app before
	// using Organization Admin powers.
	ErrAuthenticatorRequired = errors.New("authenticator required")
	// ErrAdminRecoveryHold means an Organization Admin's powers are withheld for 24 hours after they
	// replaced a lost second factor.
	ErrAdminRecoveryHold = errors.New("admin recovery hold")
	// ErrInvalidDepartmentName means the Department name is empty or longer than 120 characters.
	ErrInvalidDepartmentName = errors.New("invalid department name")
	// ErrInvalidDepartmentCode means the Department code is longer than 20 characters.
	ErrInvalidDepartmentCode = errors.New("invalid department code")
	// ErrDepartmentNameTaken means another Department of the Organization already has the name.
	ErrDepartmentNameTaken = errors.New("department name taken")
	// ErrDepartmentNotFound means the Department does not exist or is outside the caller's reach.
	ErrDepartmentNotFound = errors.New("department not found")
	// ErrInvalidDepartmentStatus means the status is neither active nor inactive.
	ErrInvalidDepartmentStatus = errors.New("invalid department status")
	// ErrDepartmentStatusUnchanged means the Department already has that status.
	ErrDepartmentStatusUnchanged = errors.New("department status unchanged")
	// ErrInvalidOrganizationStatus means the status is neither suspended nor active.
	ErrInvalidOrganizationStatus = errors.New("invalid organization status")
	// ErrOrganizationStatusUnchanged means the Organization is not in the status the change starts from.
	ErrOrganizationStatusUnchanged = errors.New("organization status unchanged")
)

package httpapi

import (
	"errors"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	codePlatformAdminRequired errorCode = "platform_admin_required"
	codeInvalidName           errorCode = "invalid_organization_name"
	codeInvalidTimeZone       errorCode = "invalid_time_zone"
	codeInvalidContactEmail   errorCode = "invalid_contact_email"
)

func classifyOrganization(err error) (apiError, bool) {
	switch {
	case errors.Is(err, organizations.ErrPlatformAdminRequired):
		return apiError{http.StatusForbidden, codePlatformAdminRequired,
			"Only a Platform Admin can do this. Log in with a Platform Admin login."}, true
	case errors.Is(err, organizations.ErrInvalidName):
		return apiError{http.StatusBadRequest, codeInvalidName,
			"The name must have between 1 and 120 characters. Enter the Organization's name and try again."}, true
	case errors.Is(err, organizations.ErrInvalidTimeZone):
		return apiError{http.StatusBadRequest, codeInvalidTimeZone,
			"The time zone was not recognized. Use an IANA name such as America/Sao_Paulo."}, true
	case errors.Is(err, identity.ErrInvalidEmail):
		return apiError{http.StatusBadRequest, codeInvalidContactEmail,
			"The contact email is not a valid address. Enter one address such as name@example.com."}, true
	default:
		return apiError{}, false
	}
}

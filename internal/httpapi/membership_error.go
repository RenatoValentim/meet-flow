package httpapi

import (
	"errors"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	codeInvalidMembershipStatus errorCode = "invalid_membership_status"
	codeMembershipEnded         errorCode = "membership_ended"
	codeInvalidEndDate          errorCode = "invalid_end_date"
	codeStatusUnchanged         errorCode = "membership_status_unchanged"
	codeInvalidDepartmentStatus errorCode = "invalid_department_status"
	codeDepartmentUnchanged     errorCode = "department_status_unchanged"
	codeInvalidOrgStatus        errorCode = "invalid_organization_status"
	codeOrganizationUnchanged   errorCode = "organization_status_unchanged"
	codeRecoveryUnavailable     errorCode = "recovery_unavailable"
	codeHoldUnavailable         errorCode = "admin_recovery_hold_unavailable"
	codeAppointmentUnavailable  errorCode = "admin_appointment_unavailable"
	codeOrganizationNotActive   errorCode = "organization_not_active"
)

func classifyMembership(err error) (apiError, bool) {
	switch {
	case errors.Is(err, directory.ErrInvalidMembershipStatus):
		return apiError{http.StatusBadRequest, codeInvalidMembershipStatus,
			"The status must be active, suspended, or ended."}, true
	case errors.Is(err, directory.ErrMembershipEnded):
		return apiError{http.StatusConflict, codeMembershipEnded,
			"This Membership ended, which is permanent. Invite the person again to give them a new Membership."}, true
	case errors.Is(err, directory.ErrInvalidEndDate):
		return apiError{http.StatusBadRequest, codeInvalidEndDate,
			"The end date must be in the future. To end the Membership now, set its status to ended."}, true
	case errors.Is(err, directory.ErrMembershipStatusUnchanged):
		return apiError{http.StatusConflict, codeStatusUnchanged,
			"The Membership already has this status. Nothing changed."}, true
	case errors.Is(err, organizations.ErrInvalidDepartmentStatus):
		return apiError{http.StatusBadRequest, codeInvalidDepartmentStatus, "The status must be active or inactive."}, true
	case errors.Is(err, organizations.ErrDepartmentStatusUnchanged):
		return apiError{http.StatusConflict, codeDepartmentUnchanged, "The Department already has this status. Nothing changed."}, true
	default:
		return classifyOrganizationStatus(err)
	}
}

func classifyOrganizationStatus(err error) (apiError, bool) {
	switch {
	case errors.Is(err, organizations.ErrInvalidOrganizationStatus):
		return apiError{http.StatusBadRequest, codeInvalidOrgStatus, "The status must be suspended or active."}, true
	case errors.Is(err, identity.ErrRecoveryUnavailable):
		return apiError{http.StatusGone, codeRecoveryUnavailable,
			"This recovery link no longer works. Request a new one from the login page."}, true
	case errors.Is(err, directory.ErrAppointmentUnavailable):
		return apiError{http.StatusGone, codeAppointmentUnavailable,
			"This confirmation link no longer works: it was used or expired. Ask nicfilms for a new one."}, true
	case errors.Is(err, directory.ErrOrganizationNotActive):
		return apiError{http.StatusConflict, codeOrganizationNotActive,
			"This Organization is not active. Reactivate it, or invite its first admin instead."}, true
	case errors.Is(err, directory.ErrHoldUnavailable):
		return apiError{http.StatusGone, codeHoldUnavailable,
			"This link no longer works: the hold was already cancelled or has ended. Contact your Organization Admins."}, true
	case errors.Is(err, organizations.ErrOrganizationStatusUnchanged):
		return apiError{http.StatusConflict, codeOrganizationUnchanged,
			"Only an Active Organization can be suspended, and only a Suspended one reactivated. Check its status."}, true
	default:
		return classifyPlatform(err)
	}
}

package httpapi

import (
	"errors"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	codeInvalidDepartmentName errorCode = "invalid_department_name"
	codeInvalidDepartmentCode errorCode = "invalid_department_code"
	codeDepartmentNameTaken   errorCode = "department_name_taken"
	codeDepartmentNotFound    errorCode = "department_not_found"
	codeInvalidDepartmentRole errorCode = "invalid_department_role"
	codeInvitationNotFound    errorCode = "invitation_not_found"
	codeAccessDenied          errorCode = "access_denied"
	codeMembershipNotFound    errorCode = "membership_not_found"
	codeAssignmentNotFound    errorCode = "assignment_not_found"
	codeRecentFactor          errorCode = "recent_second_factor_required"
	codeInvalidOrgRole        errorCode = "invalid_organization_role"
	codeAuditorNoDepartment   errorCode = "auditor_holds_no_department"
	codeAuthenticatorRequired errorCode = "authenticator_required"
	codeNoPendingEnrolment    errorCode = "no_pending_authenticator"
	codeAdminRecoveryHold     errorCode = "admin_recovery_hold"
	codeAdminNeedsApp         errorCode = "admin_needs_authenticator"
)

func classifyDepartment(err error) (apiError, bool) {
	switch {
	case errors.Is(err, organizations.ErrOrganizationAdminRequired):
		return apiError{http.StatusForbidden, codeOrganizationAdmin,
			"Only an Organization Admin can do this. Ask one of your Organization Admins to make the change."}, true
	case errors.Is(err, organizations.ErrInvalidDepartmentName):
		return apiError{http.StatusBadRequest, codeInvalidDepartmentName,
			"The name must have between 1 and 120 characters. Enter the Department's name and try again."}, true
	case errors.Is(err, organizations.ErrInvalidDepartmentCode):
		return apiError{http.StatusBadRequest, codeInvalidDepartmentCode,
			"The code can have at most 20 characters. Shorten it, or leave it empty."}, true
	case errors.Is(err, organizations.ErrDepartmentNameTaken):
		return apiError{http.StatusConflict, codeDepartmentNameTaken,
			"Another Department already has this name. Choose a different name."}, true
	case errors.Is(err, organizations.ErrDepartmentNotFound):
		return apiError{http.StatusNotFound, codeDepartmentNotFound,
			"We could not find that Department in your Organization. Check the link, or pick it from the list."}, true
	case errors.Is(err, directory.ErrInvalidDepartmentRole):
		return apiError{http.StatusBadRequest, codeInvalidDepartmentRole,
			"The role must be department_manager, collaborator, or department_reader. Choose one and try again."}, true
	case errors.Is(err, directory.ErrInvitationNotFound):
		return apiError{http.StatusNotFound, codeInvitationNotFound,
			"There is no pending Invitation with that identifier in your Organization. It may have been accepted or revoked already."}, true
	default:
		return classifyAccess(err)
	}
}

func classifyAccess(err error) (apiError, bool) {
	switch {
	case errors.Is(err, directory.ErrAccessDenied):
		return apiError{http.StatusForbidden, codeAccessDenied,
			"Your role does not allow this here. Ask an Organization Admin or this Department's Manager."}, true
	case errors.Is(err, directory.ErrMembershipNotFound):
		return apiError{http.StatusNotFound, codeMembershipNotFound,
			"We could not find that person in your Organization. Pick them from the list of people."}, true
	case errors.Is(err, directory.ErrAssignmentNotFound):
		return apiError{http.StatusNotFound, codeAssignmentNotFound,
			"That person is not in this Department. Check the list of the Department's people."}, true
	default:
		return classifyRoles(err)
	}
}

func classifyRoles(err error) (apiError, bool) {
	switch {
	case errors.Is(err, directory.ErrRecentSecondFactorRequired), errors.Is(err, identity.ErrRecentSecondFactorRequired):
		return apiError{http.StatusForbidden, codeRecentFactor,
			"For your safety, this needs a second factor from the last 15 minutes. Log in again, then retry."}, true
	case errors.Is(err, directory.ErrInvalidOrganizationRole):
		return apiError{http.StatusBadRequest, codeInvalidOrgRole,
			"The role must be organization_admin, organization_auditor, or empty to remove it."}, true
	case errors.Is(err, directory.ErrAuditorHoldsNoDepartment):
		return apiError{http.StatusConflict, codeAuditorNoDepartment,
			"An Organization Auditor cannot be in a Department. Remove their Departments first, or choose another role."}, true
	case errors.Is(err, organizations.ErrAuthenticatorRequired):
		return apiError{http.StatusForbidden, codeAuthenticatorRequired,
			"Organization Admins must use an authenticator app. Enrol one in your session settings, then retry."}, true
	case errors.Is(err, organizations.ErrAdminRecoveryHold):
		return apiError{http.StatusForbidden, codeAdminRecoveryHold,
			"Your admin powers return 24 hours after you replaced your second factor. Everything else works now."}, true
	case errors.Is(err, identity.ErrAdminNeedsAuthenticator):
		return apiError{http.StatusConflict, codeAdminNeedsApp,
			"Organization Admins must use an authenticator app. Choose authenticator_app instead."}, true
	case errors.Is(err, identity.ErrNoPendingAuthenticator):
		return apiError{http.StatusConflict, codeNoPendingEnrolment,
			"Start the authenticator enrolment first, then confirm it with a code from the app."}, true
	default:
		return classifyMembership(err)
	}
}

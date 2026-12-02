package httpapi

import (
	"errors"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/directory"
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
		return apiError{}, false
	}
}

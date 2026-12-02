package httpapi

import (
	"errors"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/directory"
)

const (
	codeInvalidMembershipStatus errorCode = "invalid_membership_status"
	codeMembershipEnded         errorCode = "membership_ended"
	codeInvalidEndDate          errorCode = "invalid_end_date"
	codeStatusUnchanged         errorCode = "membership_status_unchanged"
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
	default:
		return apiError{}, false
	}
}

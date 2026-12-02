package httpapi

import (
	"errors"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const messagePlatformAdminRequired = "Only a Platform Admin can do this. Log in with a Platform Admin login."

const (
	codePlatformRequired       errorCode = "platform_admin_required"
	codeEmailInUse             errorCode = "email_in_use"
	codePlatformInvitationGone errorCode = "invitation_unavailable"
	codeSelfAuthorization      errorCode = "self_authorization"
	codeRecoveryAuthorization  errorCode = "recovery_authorization_required"
	codeUserNotFound           errorCode = "platform_admin_not_found"
	codeUnknownUser            errorCode = "user_not_found"
	codeSelfBlock              errorCode = "self_block"
)

func classifyPlatform(err error) (apiError, bool) {
	switch {
	case errors.Is(err, identity.ErrPlatformAdminRequired):
		return apiError{http.StatusForbidden, codePlatformRequired, messagePlatformAdminRequired}, true
	case errors.Is(err, identity.ErrEmailInUse):
		return apiError{http.StatusConflict, codeEmailInUse, "This email already has a login or a pending invitation. Use another email."}, true
	case errors.Is(err, identity.ErrInvitationUnavailable):
		return apiError{http.StatusGone, codePlatformInvitationGone, "This invitation can no longer be used. Ask a Platform Admin for a new one."}, true
	case errors.Is(err, identity.ErrSelfAuthorization):
		return apiError{http.StatusForbidden, codeSelfAuthorization, "Another Platform Admin must authorize your recovery."}, true
	case errors.Is(err, identity.ErrRecoveryAuthorizationRequired):
		return apiError{http.StatusForbidden, codeRecoveryAuthorization,
			"A Platform Admin's recovery needs another Platform Admin's authorization. Ask one, then retry within an hour."}, true
	case errors.Is(err, identity.ErrPlatformAdminNotFound):
		return apiError{http.StatusNotFound, codeUserNotFound, "We could not find that Platform Admin. Pick one from the list."}, true
	case errors.Is(err, identity.ErrUserNotFound):
		return apiError{http.StatusNotFound, codeUnknownUser, "No User has this email. Check it and try again."}, true
	case errors.Is(err, identity.ErrSelfBlock):
		return apiError{http.StatusConflict, codeSelfBlock, "You cannot block yourself. Ask another Platform Admin."}, true
	default:
		return apiError{}, false
	}
}

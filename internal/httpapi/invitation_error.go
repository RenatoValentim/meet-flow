package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	codeInvitationUnavailable    errorCode = "invitation_unavailable"
	codeInvitationExpired        errorCode = "invitation_expired"
	codeEmailCodeInvalid         errorCode = "email_code_invalid"
	codeEmailCodeNotActive       errorCode = "email_code_not_active"
	codeEmailProofInvalid        errorCode = "email_proof_invalid"
	codeAccountNotSetUp          errorCode = "account_not_set_up"
	codeAuthenticatorCodeInvalid errorCode = "authenticator_code_invalid"
	codeAccountExists            errorCode = "account_exists"
	codePlatformAdminNotMember   errorCode = "platform_admin_cannot_be_member"
	codeOrganizationNotFound     errorCode = "organization_not_found"
	codeOrganizationNotPending   errorCode = "organization_not_pending"
	codeInvitationStillValid     errorCode = "invitation_still_valid"
	codeInvalidInviteeEmail      errorCode = "invalid_invitee_email"
	codeInvalidPersonName        errorCode = "invalid_name"
	codeInvalidJobTitle          errorCode = "invalid_job_title"
	codeUnknownSecondFactor      errorCode = "unknown_second_factor"
	codeExistingLoginRefused     errorCode = "existing_login_refused"
	codeAlreadyMember            errorCode = "already_member"
	codePasswordTooShort         errorCode = "password_too_short"
	codePasswordTooLong          errorCode = "password_too_long"
	codePasswordTooWellKnown     errorCode = "password_too_well_known"
	codeTooManyAttempts          errorCode = "too_many_attempts"
)

type invitationFailure struct {
	target  error
	failure apiError
}

func loginAcceptanceFailures() []invitationFailure {
	return []invitationFailure{
		{directory.ErrAccountExists, apiError{http.StatusConflict, codeAccountExists,
			"This email already has a login. Accept with your current password and second factor instead."}},
		{directory.ErrExistingLoginRefused, apiError{http.StatusUnauthorized, codeExistingLoginRefused,
			"The password or code is incorrect. Use the password and second factor you already log in with."}},
		{directory.ErrAlreadyMember, apiError{http.StatusConflict, codeAlreadyMember,
			"You already belong to this Organization. Log in and choose it to work there."}},
	}
}

func invitationFailures() []invitationFailure {
	return append(loginAcceptanceFailures(), []invitationFailure{
		{directory.ErrInvitationUnavailable, apiError{http.StatusGone, codeInvitationUnavailable,
			"This Invitation can no longer be used. Ask the person who invited you to send a new one."}},
		{directory.ErrInvitationExpired, apiError{http.StatusGone, codeInvitationExpired,
			"This Invitation expired. Ask nicfilms to resend it."}},
		{directory.ErrEmailCodeInvalid, apiError{http.StatusUnauthorized, codeEmailCodeInvalid,
			"That code is not correct. Check the code in your email and try again."}},
		{directory.ErrEmailCodeNotActive, apiError{http.StatusConflict, codeEmailCodeNotActive,
			"There is no valid code for this Invitation. Request a new code and try again."}},
		{directory.ErrProofInvalid, apiError{http.StatusForbidden, codeEmailProofInvalid,
			"Confirm the code sent to your email first, then continue."}},
		{directory.ErrAccountNotSetUp, apiError{http.StatusConflict, codeAccountNotSetUp,
			"Create your password and add the authenticator app before confirming it."}},
		{directory.ErrAuthenticatorCodeInvalid, apiError{http.StatusUnauthorized, codeAuthenticatorCodeInvalid,
			messageAuthenticatorCodeRefused}},
		{directory.ErrPlatformAdminCannotHoldMembership, apiError{http.StatusConflict, codePlatformAdminNotMember,
			"A Platform Admin cannot join an Organization. Invite a different email address."}},
		{directory.ErrOrganizationNotFound, apiError{http.StatusNotFound, codeOrganizationNotFound,
			"No such Organization. Check the identifier and try again."}},
		{directory.ErrOrganizationNotPending, apiError{http.StatusConflict, codeOrganizationNotPending,
			"This Organization is already active. Its Organization Admins invite new people."}},
		{directory.ErrInvitationStillValid, apiError{http.StatusConflict, codeInvitationStillValid,
			"An Invitation to this Organization is still valid. Send another after it expires."}},
		{directory.ErrInvalidInviteeEmail, apiError{http.StatusBadRequest, codeInvalidInviteeEmail,
			"The email is not a valid address. Enter one address such as name@example.com."}},
		{directory.ErrInvalidName, apiError{http.StatusBadRequest, codeInvalidPersonName,
			"The name must have between 1 and 120 characters. Enter your name and try again."}},
		{directory.ErrInvalidJobTitle, apiError{http.StatusBadRequest, codeInvalidJobTitle,
			"The job title can have at most 120 characters. Shorten it and try again."}},
		{identity.ErrInvalidSecondFactor, apiError{http.StatusBadRequest, codeUnknownSecondFactor,
			"Choose authenticator_app or email_code as your second factor."}},
		{identity.ErrPasswordTooShort, apiError{http.StatusBadRequest, codePasswordTooShort,
			"The password needs at least 8 characters."}},
		{identity.ErrPasswordTooLong, apiError{http.StatusBadRequest, codePasswordTooLong,
			"The password can have at most 128 characters."}},
		{identity.ErrPasswordTooWellKnown, apiError{http.StatusBadRequest, codePasswordTooWellKnown,
			"That password is too well known. Choose a different one."}},
	}...)
}

func classifyInvitation(err error) (apiError, bool) {
	var limited *directory.TooManyAttemptsError
	if errors.As(err, &limited) {
		minutes := max(1, int((limited.RetryAfter+time.Minute-1)/time.Minute))
		return apiError{http.StatusTooManyRequests, codeTooManyAttempts,
			fmt.Sprintf("Too many attempts. Try again in %d minute(s).", minutes)}, true
	}
	for _, candidate := range invitationFailures() {
		if errors.Is(err, candidate.target) {
			return candidate.failure, true
		}
	}
	return apiError{}, false
}

func retryAfterOf(err error) string {
	var limited *directory.TooManyAttemptsError
	if !errors.As(err, &limited) {
		return retryAfterSeconds
	}
	seconds := (limited.RetryAfter + time.Second - 1) / time.Second
	return strconv.Itoa(int(seconds))
}

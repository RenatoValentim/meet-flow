package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	retryAfterHeader  = "Retry-After"
	retryAfterSeconds = "5"
)

const messageAuthenticatorCodeRefused = "That code was not accepted. Wait for a new code in your authenticator app and try again."

type errorCode string

const (
	codeInvalidRequest         errorCode = "invalid_request"
	codeRequestTooLarge        errorCode = "request_too_large"
	codeInvalidCredentials     errorCode = "invalid_credentials"
	codeInvalidSecondFactor    errorCode = "invalid_second_factor_code"
	codeLoginAttemptEnded      errorCode = "login_attempt_ended"
	codeAuthenticationRequired errorCode = "authentication_required"
	codeBusy                   errorCode = "busy"
	codeInternal               errorCode = "internal_error"
)

type apiError struct {
	status  int
	code    errorCode
	message string
}

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    errorCode `json:"code"`
	Message string    `json:"message"`
}

func invalidRequestError() apiError {
	return apiError{http.StatusBadRequest, codeInvalidRequest,
		"The request could not be read. Send a JSON body with only the expected fields."}
}

func requestTooLargeError() apiError {
	return apiError{http.StatusRequestEntityTooLarge, codeRequestTooLarge,
		"The request is too large. Send only the expected fields."}
}

func classify(err error) apiError {
	for _, known := range []func(error) (apiError, bool){
		classifyInvitation, classifyTranscript, classifyMeetingDenial, classifyOrganization,
	} {
		if failure, ok := known(err); ok {
			return failure
		}
	}
	switch {
	case errors.Is(err, identity.ErrInvalidCredentials):
		return apiError{http.StatusUnauthorized, codeInvalidCredentials,
			"The email or password is incorrect. Check them and try again."}
	case errors.Is(err, identity.ErrInvalidSecondFactorCode):
		return apiError{http.StatusUnauthorized, codeInvalidSecondFactor,
			messageAuthenticatorCodeRefused}
	case errors.Is(err, identity.ErrLoginAttemptEnded):
		return apiError{http.StatusUnauthorized, codeLoginAttemptEnded,
			"This login step has ended. Log in again with your email and password."}
	case errors.Is(err, identity.ErrUnauthenticated):
		return apiError{http.StatusUnauthorized, codeAuthenticationRequired,
			"You are not logged in, or your session has ended. Log in to continue."}
	case errors.Is(err, identity.ErrBusy):
		return apiError{http.StatusServiceUnavailable, codeBusy,
			"The service is busy right now. Try again in a few seconds."}
	default:
		return apiError{http.StatusInternalServerError, codeInternal,
			"Something went wrong on our side. Try again in a moment."}
	}
}

func (a *api) writeFailure(w http.ResponseWriter, r *http.Request, err error) {
	failure := classify(err)
	switch failure.code {
	case codeInternal:
		a.logger.ErrorContext(r.Context(), "request failed",
			slog.String(logKeyRoute, r.Pattern), slog.String(logKeyError, err.Error()))
	case codeBusy:
		w.Header().Set(retryAfterHeader, retryAfterSeconds)
	case codeTooManyAttempts:
		w.Header().Set(retryAfterHeader, retryAfterOf(err))
	case codeTranscriptRetryLimit:
		w.Header().Set(retryAfterHeader, transcriptRetryAfter(err))
	case codeAuthenticationRequired:
		w.Header().Set(wwwAuthenticateHeader, bearerScheme)
	}
	writeError(w, failure)
}

func writeError(w http.ResponseWriter, failure apiError) {
	writeJSON(w, failure.status, errorBody{Error: errorDetail{Code: failure.code, Message: failure.message}})
}

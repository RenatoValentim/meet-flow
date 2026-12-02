package httpapi

import (
	"context"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	routeStartEnrolment   = "POST /session/authenticator"
	routeConfirmEnrolment = "POST /session/authenticator/confirmation"
)

// AuthenticatorEnroller lets a User enrol an authenticator app as their second factor.
type AuthenticatorEnroller interface {
	StartAuthenticatorEnrolment(ctx context.Context, session identity.CurrentSession) (string, error)
	ConfirmAuthenticatorEnrolment(ctx context.Context, session identity.CurrentSession, code string) error
}

// WithAuthenticatorEnrolment adds the routes that enrol an authenticator app.
func WithAuthenticatorEnrolment(enroller AuthenticatorEnroller) Option {
	return func(a *api, mux *http.ServeMux) {
		a.enroller = enroller
		mux.HandleFunc(routeStartEnrolment, a.startEnrolment)
		mux.HandleFunc(routeConfirmEnrolment, a.confirmEnrolment)
	}
}

func (a *api) startEnrolment(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	uri, err := a.enroller.StartAuthenticatorEnrolment(r.Context(), session)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, authenticatorResponse{
		SecondFactor: string(identity.SecondFactorAuthenticatorApp), AuthenticatorURI: uri,
	})
}

func (a *api) confirmEnrolment(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request acceptRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	if err := a.enroller.ConfirmAuthenticatorEnrolment(r.Context(), session, request.Code); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

package httpapi

import (
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type secondFactorRequest struct {
	Code string `json:"code"`
}

type tokenResponse struct {
	LoginAttemptToken    string    `json:"login_attempt_token,omitempty"`
	SessionToken         string    `json:"session_token,omitempty"`
	ExpiresAt            time.Time `json:"expires_at"`
	ActiveOrganizationID string    `json:"active_organization_id,omitempty"`
	SecondFactor         string    `json:"second_factor,omitempty"`
}

func (a *api) beginLogin(w http.ResponseWriter, r *http.Request) {
	var request credentialsRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	attempt, err := a.authenticator.BeginLogin(r.Context(), request.Email, request.Password)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse{
		LoginAttemptToken: string(attempt.Token),
		ExpiresAt:         attempt.ExpiresAt,
		SecondFactor:      string(attempt.SecondFactor),
	})
}

func (a *api) completeLogin(w http.ResponseWriter, r *http.Request) {
	attemptToken, ok := bearerToken(r)
	if !ok {
		a.writeFailure(w, r, identity.ErrUnauthenticated)
		return
	}
	var request secondFactorRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	session, err := a.authenticator.CompleteLogin(r.Context(), attemptToken, request.Code)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	setSessionCookie(w, string(session.Token), session.ExpiresAt)
	writeJSON(w, http.StatusCreated, tokenResponse{
		SessionToken:         string(session.Token),
		ExpiresAt:            session.ExpiresAt,
		ActiveOrganizationID: string(session.ActiveOrganization),
	})
}

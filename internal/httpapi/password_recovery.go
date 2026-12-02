package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	routeRequestRecovery  = "POST /password-recovery"
	routeViewRecovery     = "GET /password-recovery/{token}"
	routeCompleteRecovery = "POST /password-recovery/{token}"
)

// PasswordRecoverer recovers forgotten passwords through emailed links.
type PasswordRecoverer interface {
	RequestRecovery(ctx context.Context, email string) error
	ViewRecovery(ctx context.Context, token string) (identity.Recovery, identity.SecondFactor, error)
	CompleteRecovery(ctx context.Context, token, password, code string) error
}

type recoveryRequest struct {
	Email string `json:"email"`
}

type recoveryAcceptedResponse struct {
	Message string `json:"message"`
}

type recoveryViewResponse struct {
	ExpiresAt    time.Time `json:"expires_at"`
	SecondFactor string    `json:"second_factor"`
}

type completeRecoveryRequest struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

// WithPasswordRecovery adds the routes that recover a forgotten password.
func WithPasswordRecovery(recoverer PasswordRecoverer) Option {
	return func(a *api, mux *http.ServeMux) {
		a.recoverer = recoverer
		mux.HandleFunc(routeRequestRecovery, a.requestRecovery)
		mux.HandleFunc(routeViewRecovery, a.viewRecovery)
		mux.HandleFunc(routeCompleteRecovery, a.completeRecovery)
	}
}

func (a *api) requestRecovery(w http.ResponseWriter, r *http.Request) {
	var request recoveryRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	if err := a.recoverer.RequestRecovery(r.Context(), request.Email); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, recoveryAcceptedResponse{
		Message: "If this email can log in, a recovery link is on its way. It works once, for 30 minutes.",
	})
}

func (a *api) viewRecovery(w http.ResponseWriter, r *http.Request) {
	recovery, factor, err := a.recoverer.ViewRecovery(r.Context(), r.PathValue(pathToken))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, recoveryViewResponse{ExpiresAt: recovery.ExpiresAt, SecondFactor: string(factor)})
}

func (a *api) completeRecovery(w http.ResponseWriter, r *http.Request) {
	var request completeRecoveryRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	if err := a.recoverer.CompleteRecovery(r.Context(), r.PathValue(pathToken), request.Password, request.Code); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

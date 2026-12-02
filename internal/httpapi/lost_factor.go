package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	routeReplaceLostFactor = "POST /password-recovery/{token}/new-second-factor"
	routeConfirmLostFactor = "POST /password-recovery/{token}/new-second-factor/confirmation"
	routeViewHold          = "GET /admin-recovery-holds/{token}"
	routeCancelHold        = "POST /admin-recovery-holds/{token}/cancellation"
)

// LostFactorReplacer replaces a lost second factor through a recovery link.
type LostFactorReplacer interface {
	ReplaceLostFactor(ctx context.Context, token, password, factor string) (string, error)
	ConfirmLostFactor(ctx context.Context, token, code string) error
}

// HoldCanceller cancels Admin Recovery Holds through their link.
type HoldCanceller interface {
	ViewHold(ctx context.Context, token string) (time.Time, error)
	CancelHold(ctx context.Context, token string) error
}

type lostFactorRequest struct {
	Password     string `json:"password"`
	SecondFactor string `json:"second_factor"`
}

type holdResponse struct {
	Until time.Time `json:"until"`
}

// WithLostFactorRecovery adds the routes that replace a lost second factor and cancel Admin Recovery
// Holds.
func WithLostFactorRecovery(replacer LostFactorReplacer, canceller HoldCanceller) Option {
	return func(a *api, mux *http.ServeMux) {
		a.replacer, a.canceller = replacer, canceller
		mux.HandleFunc(routeReplaceLostFactor, a.replaceLostFactor)
		mux.HandleFunc(routeConfirmLostFactor, a.confirmLostFactor)
		mux.HandleFunc(routeViewHold, a.viewHold)
		mux.HandleFunc(routeCancelHold, a.cancelHold)
	}
}

func (a *api) replaceLostFactor(w http.ResponseWriter, r *http.Request) {
	var request lostFactorRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	uri, err := a.replacer.ReplaceLostFactor(r.Context(), r.PathValue(pathToken), request.Password, request.SecondFactor)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	if uri == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, authenticatorResponse{SecondFactor: string(identity.SecondFactorAuthenticatorApp), AuthenticatorURI: uri})
}

func (a *api) confirmLostFactor(w http.ResponseWriter, r *http.Request) {
	var request acceptRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	if err := a.replacer.ConfirmLostFactor(r.Context(), r.PathValue(pathToken), request.Code); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) viewHold(w http.ResponseWriter, r *http.Request) {
	until, err := a.canceller.ViewHold(r.Context(), r.PathValue(pathToken))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, holdResponse{Until: until})
}

func (a *api) cancelHold(w http.ResponseWriter, r *http.Request) {
	if err := a.canceller.CancelHold(r.Context(), r.PathValue(pathToken)); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

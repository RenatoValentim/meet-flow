// Package httpapi exposes the application's capabilities over HTTP with JSON.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	routeLogin        = "POST /login"
	routeSecondFactor = "POST /login/second-factor"
	routeReadSession  = "GET /session"
	routeEndSession   = "DELETE /session"
)

// Authenticator runs login and session operations.
type Authenticator interface {
	BeginLogin(ctx context.Context, email, password string) (identity.IssuedToken, error)
	CompleteLogin(ctx context.Context, attemptToken, code string) (identity.IssuedToken, error)
	Authenticate(ctx context.Context, token string) (identity.CurrentSession, error)
	EndSession(ctx context.Context, token string) error
}

type api struct {
	authenticator Authenticator
	logger        *slog.Logger
}

// NewHandler returns the HTTP handler of the API. It logs one identifier-only line per request.
func NewHandler(authenticator Authenticator, logger *slog.Logger) http.Handler {
	a := &api{authenticator: authenticator, logger: logger}

	mux := http.NewServeMux()
	mux.HandleFunc(routeLogin, a.beginLogin)
	mux.HandleFunc(routeSecondFactor, a.completeLogin)
	mux.HandleFunc(routeReadSession, a.readSession)
	mux.HandleFunc(routeEndSession, a.endSession)
	return a.observe(mux)
}

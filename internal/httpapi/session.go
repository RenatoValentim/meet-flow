package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	authorizationHeader   = "Authorization"
	wwwAuthenticateHeader = "WWW-Authenticate"
	bearerScheme          = "Bearer"
	bearerPrefix          = bearerScheme + " "
)

type sessionResponse struct {
	ExpiresAt time.Time `json:"expires_at"`
}

func bearerToken(r *http.Request) (string, bool) {
	token, found := strings.CutPrefix(r.Header.Get(authorizationHeader), bearerPrefix)
	return token, found && token != ""
}

func (a *api) readSession(w http.ResponseWriter, r *http.Request) {
	token, ok := sessionToken(r)
	if !ok {
		a.writeFailure(w, r, identity.ErrUnauthenticated)
		return
	}
	session, err := a.authenticator.Authenticate(r.Context(), token)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sessionResponse{ExpiresAt: session.ExpiresAt})
}

func (a *api) endSession(w http.ResponseWriter, r *http.Request) {
	token, ok := sessionToken(r)
	if !ok {
		a.writeFailure(w, r, identity.ErrUnauthenticated)
		return
	}
	if err := a.authenticator.EndSession(r.Context(), token); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

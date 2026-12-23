package httpapi

import (
	"net/http"
	"strings"
	"time"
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
	token, ok := a.sessionToken(w, r)
	if !ok {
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
	token, ok := a.sessionToken(w, r)
	if !ok {
		return
	}
	if err := a.authenticator.EndSession(r.Context(), token); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

package httpapi

import (
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	sessionCookieName = "__Host-meet_flow_session"
	sessionCookiePath = "/"
	originHeader      = "Origin"

	codeOriginNotAllowed errorCode = "origin_not_allowed"
)

// WithPublicOrigin sets the origin of the web app, such as https://meet.example. A request
// authenticated by the session cookie that changes data is refused unless its Origin header is
// exactly this origin (SES-7). Without it, every such request is refused. A request that does not use
// the session, such as a login, is never checked, even when it carries a cookie.
func WithPublicOrigin(origin string) Option {
	return func(a *api, _ *http.ServeMux) {
		a.publicOrigin = origin
	}
}

func originNotAllowedError() apiError {
	return apiError{http.StatusForbidden, codeOriginNotAllowed,
		"This request did not come from the app. Reload the app and try again."}
}

func sessionCookie(value string) *http.Cookie {
	return &http.Cookie{
		Name: sessionCookieName, Value: value, Path: sessionCookiePath,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	}
}

func setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	cookie := sessionCookie(token)
	cookie.Expires = expiresAt
	http.SetCookie(w, cookie)
}

func clearSessionCookie(w http.ResponseWriter) {
	cookie := sessionCookie("")
	cookie.MaxAge = -1
	http.SetCookie(w, cookie)
}

func (a *api) sessionToken(w http.ResponseWriter, r *http.Request) (string, bool) {
	if token, ok := bearerToken(r); ok {
		return token, true
	}
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		a.writeFailure(w, r, identity.ErrUnauthenticated)
		return "", false
	}
	if changesData(r.Method) && (a.publicOrigin == "" || r.Header.Get(originHeader) != a.publicOrigin) {
		writeError(w, originNotAllowedError())
		return "", false
	}
	return cookie.Value, true
}

func changesData(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

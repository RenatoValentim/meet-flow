package httpapi

import (
	"net/http"
	"time"
)

const (
	sessionCookieName = "__Host-meet_flow_session"
	sessionCookiePath = "/"
	originHeader      = "Origin"

	codeOriginNotAllowed errorCode = "origin_not_allowed"
)

// WithPublicOrigin sets the origin of the web app, such as https://meet.example. A request
// authenticated by the session cookie that changes data is refused unless its Origin header is
// exactly this origin (SES-7). Without it, every such request is refused.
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

func sessionToken(r *http.Request) (string, bool) {
	if token, ok := bearerToken(r); ok {
		return token, true
	}
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return "", false
	}
	return cookie.Value, true
}

func changesData(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

func (a *api) requireAppOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, bearer := bearerToken(r)
		_, cookieErr := r.Cookie(sessionCookieName)
		if !bearer && cookieErr == nil && changesData(r.Method) &&
			(a.publicOrigin == "" || r.Header.Get(originHeader) != a.publicOrigin) {
			writeError(w, originNotAllowedError())
			return
		}
		next.ServeHTTP(w, r)
	})
}

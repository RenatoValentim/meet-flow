package httpapi_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/httpapi"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	sessionCookieName = "__Host-meet_flow_session"
	appOrigin         = "https://meet.example"
	cookieSessionID   = "cookie-session-token"
)

func sessionEnd() time.Time {
	return time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC)
}

func TestFunctionalConfirmingTheSecondFactorSetsTheSessionCookie(t *testing.T) {
	handler := webHandler(&recordingAuthenticator{})
	request := httptest.NewRequest(http.MethodPost, "/login/second-factor", strings.NewReader(`{"code":"123456"}`))
	request.Header.Set("Authorization", "Bearer attempt")
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	cookie := cookieNamed(recorder, sessionCookieName)
	if cookie == nil {
		t.Fatalf("no session cookie in %v", recorder.Result().Header["Set-Cookie"])
	}
	if cookie.Value != cookieSessionID || !cookie.HttpOnly || !cookie.Secure ||
		cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" || cookie.Domain != "" ||
		!cookie.Expires.Equal(sessionEnd()) {
		t.Errorf("cookie = %+v", cookie)
	}
	if !strings.Contains(recorder.Body.String(), cookieSessionID) {
		t.Errorf("Bearer clients lost the session token: %s", recorder.Body)
	}
}

func TestFunctionalAFailedSecondFactorSetsNoCookie(t *testing.T) {
	handler := webHandler(failingAuthenticator{err: identity.ErrInvalidSecondFactorCode})
	request := httptest.NewRequest(http.MethodPost, "/login/second-factor", strings.NewReader(`{"code":"123456"}`))
	request.Header.Set("Authorization", "Bearer attempt")
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if cookies := recorder.Result().Header["Set-Cookie"]; len(cookies) != 0 {
		t.Errorf("cookies set on failure: %v", cookies)
	}
}

func TestFunctionalSessionRoutesAcceptTheCookie(t *testing.T) {
	chooser := &recordingChooser{}
	options := []httpapi.Option{httpapi.WithOrganizationAccess(chooser, noOrganizationViewer{})}
	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/session", ""},
		{http.MethodGet, "/platform/audit-records", ""},
		{http.MethodGet, "/organizations/some", ""},
		{http.MethodPut, "/session/active-organization", `{"organization_id":"some"}`},
		{http.MethodDelete, "/session", ""},
	}
	for _, route := range routes {
		authenticator := &recordingAuthenticator{}
		handler := webHandler(authenticator, options...)
		request := withCookie(httptest.NewRequest(route.method, route.path, strings.NewReader(route.body)))
		request.Header.Set("Origin", appOrigin)
		recorder := httptest.NewRecorder()

		handler.ServeHTTP(recorder, request)

		if recorder.Code == http.StatusUnauthorized || recorder.Code == http.StatusForbidden {
			t.Errorf("%s %s with the cookie: status %d: %s", route.method, route.path, recorder.Code, recorder.Body)
		}
		used := append(append(authenticator.authenticated, authenticator.ended...), chooser.tokens...)
		if len(used) == 0 || used[len(used)-1] != cookieSessionID {
			t.Errorf("%s %s did not use the cookie token: %v", route.method, route.path, used)
		}
	}
}

func TestFunctionalBearerTokenWinsOverTheCookie(t *testing.T) {
	authenticator := &recordingAuthenticator{}
	handler := webHandler(authenticator)
	request := withCookie(httptest.NewRequest(http.MethodGet, "/session", nil))
	request.Header.Set("Authorization", "Bearer native-token")

	handler.ServeHTTP(httptest.NewRecorder(), request)

	if len(authenticator.authenticated) != 1 || authenticator.authenticated[0] != "native-token" {
		t.Errorf("authenticated %v", authenticator.authenticated)
	}
}

func TestFunctionalCookieRequestsThatChangeDataMustComeFromTheAppOrigin(t *testing.T) {
	cases := []struct {
		name, origin string
		refused      bool
	}{
		{"missing origin", "", true},
		{"other site", "https://evil.example", true},
		{"same host other scheme", "http://meet.example", true},
		{"opaque origin", "null", true},
		{"app origin", appOrigin, false},
	}
	for _, c := range cases {
		authenticator := &recordingAuthenticator{}
		handler := webHandler(authenticator)
		request := withCookie(httptest.NewRequest(http.MethodPost, "/organizations", strings.NewReader(`{"name":"x"}`)))
		if c.origin != "" {
			request.Header.Set("Origin", c.origin)
		}
		recorder := httptest.NewRecorder()

		handler.ServeHTTP(recorder, request)

		if got := recorder.Code == http.StatusForbidden; got != c.refused {
			t.Errorf("%s: status %d, refused %t", c.name, recorder.Code, c.refused)
		}
		if c.refused {
			if len(authenticator.authenticated) != 0 {
				t.Errorf("%s: the session was used", c.name)
			}
			if !strings.Contains(recorder.Body.String(), `"origin_not_allowed"`) || !strings.Contains(recorder.Body.String(), "message") {
				t.Errorf("%s: body %s", c.name, recorder.Body)
			}
		}
	}
}

func TestFunctionalOriginIsNotCheckedForBearerRequestsOrReads(t *testing.T) {
	cases := []struct {
		name, method, path string
		cookie, bearer     bool
	}{
		{"bearer change", http.MethodPost, "/organizations", false, true},
		{"bearer change with a stale cookie", http.MethodPost, "/organizations", true, true},
		{"cookie read", http.MethodGet, "/session", true, false},
	}
	for _, c := range cases {
		handler := webHandler(&recordingAuthenticator{})
		request := httptest.NewRequest(c.method, c.path, strings.NewReader(`{"name":"x"}`))
		if c.cookie {
			withCookie(request)
		}
		if c.bearer {
			request.Header.Set("Authorization", "Bearer token")
		}
		recorder := httptest.NewRecorder()

		handler.ServeHTTP(recorder, request)

		if recorder.Code == http.StatusForbidden {
			t.Errorf("%s: refused: %s", c.name, recorder.Body)
		}
	}
}

func TestFunctionalCookieChangesAreRefusedWhenNoAppOriginIsConfigured(t *testing.T) {
	handler := httpapi.NewHandler(&recordingAuthenticator{}, failingOrganizations{}, slog.New(slog.DiscardHandler))
	request := withCookie(httptest.NewRequest(http.MethodPost, "/organizations", strings.NewReader(`{"name":"x"}`)))
	request.Header.Set("Origin", "")
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Errorf("status %d", recorder.Code)
	}
}

func TestFunctionalSigningOutRevokesTheSessionAndClearsTheCookie(t *testing.T) {
	authenticator := &recordingAuthenticator{}
	handler := webHandler(authenticator)
	request := withCookie(httptest.NewRequest(http.MethodDelete, "/session", nil))
	request.Header.Set("Origin", appOrigin)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent || len(authenticator.ended) != 1 || authenticator.ended[0] != cookieSessionID {
		t.Fatalf("status %d, ended %v", recorder.Code, authenticator.ended)
	}
	cookie := cookieNamed(recorder, sessionCookieName)
	if cookie == nil || cookie.Value != "" || cookie.MaxAge >= 0 || !cookie.HttpOnly || !cookie.Secure ||
		cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" || cookie.Domain != "" {
		t.Errorf("cleared cookie = %+v", cookie)
	}
}

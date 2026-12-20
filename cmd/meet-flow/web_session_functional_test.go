package main

import (
	"net/http"
	"strings"
	"testing"
)

const webSessionCookie = "__Host-meet_flow_session"

func (h *harness) cookieRequest(method, path, cookie, origin string) apiResponse {
	h.t.Helper()
	req, err := http.NewRequest(method, h.server.URL+path, strings.NewReader(""))
	if err != nil {
		h.t.Fatalf("new request: %v", err)
	}
	req.AddCookie(&http.Cookie{Name: webSessionCookie, Value: cookie})
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	return h.do(req)
}

func sessionCookieOf(t *testing.T, res apiResponse) *http.Cookie {
	t.Helper()
	response := http.Response{Header: res.header}
	for _, cookie := range response.Cookies() {
		if cookie.Name == webSessionCookie {
			return cookie
		}
	}
	t.Fatalf("no %s cookie in %v", webSessionCookie, res.header["Set-Cookie"])
	return nil
}

func TestFunctionalWebSessionLivesInTheCookieUntilSignOut(t *testing.T) {
	h := newHarness(t)
	secret := h.createFirstAdmin()
	now := h.clock.Now()

	second := h.request(http.MethodPost, secondFactorPath, h.beginLogin(), codeBody(h.code(secret)))
	cookie := sessionCookieOf(t, second)
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" ||
		cookie.Domain != "" || !cookie.Expires.Equal(expiry(t, second).Truncate(1e9)) {
		t.Fatalf("cookie = %+v", cookie)
	}
	if cookie.Expires.Before(now) || cookie.Value != second.field(t, "session_token") {
		t.Fatalf("cookie = %+v", cookie)
	}

	if read := h.cookieRequest(http.MethodGet, sessionPath, cookie.Value, ""); read.status != http.StatusOK {
		t.Fatalf("read with cookie: %d %s", read.status, read.body)
	}
	if refused := h.cookieRequest(http.MethodDelete, sessionPath, cookie.Value, "https://evil.example"); refused.status != http.StatusForbidden ||
		refused.errorCode(t) != "origin_not_allowed" {
		t.Fatalf("sign out from another site: %d %s", refused.status, refused.body)
	}
	if read := h.cookieRequest(http.MethodGet, sessionPath, cookie.Value, ""); read.status != http.StatusOK {
		t.Fatalf("session ended by a refused request: %d", read.status)
	}

	out := h.cookieRequest(http.MethodDelete, sessionPath, cookie.Value, testBaseURL)
	if out.status != http.StatusNoContent || sessionCookieOf(t, out).MaxAge >= 0 {
		t.Fatalf("sign out: %d %v", out.status, out.header["Set-Cookie"])
	}
	if read := h.cookieRequest(http.MethodGet, sessionPath, cookie.Value, ""); read.status != http.StatusUnauthorized {
		t.Fatalf("read after sign out: %d", read.status)
	}
	if read := h.request(http.MethodGet, sessionPath, cookie.Value, ""); read.status != http.StatusUnauthorized {
		t.Fatalf("bearer read after sign out: %d", read.status)
	}
}

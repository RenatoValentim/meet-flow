package main

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	loginPath        = "/login"
	secondFactorPath = "/login/second-factor"
	sessionPath      = "/session"
	attemptEnded     = "login_attempt_ended"
	wrongCode        = "invalid_second_factor_code"
)

func expiry(t *testing.T, res apiResponse) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, res.field(t, "expires_at"))
	if err != nil {
		t.Fatalf("parse expires_at: %v", err)
	}
	return at
}

func differentCode(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

func TestFunctionalLoginStepsReportTheirExpiry(t *testing.T) {
	h := newHarness(t)
	secret := h.createFirstAdmin()
	now := h.clock.Now()

	login := h.request(http.MethodPost, loginPath, "", credentialsBody(t, adminEmail, adminPassword))
	if got := expiry(t, login); !got.Equal(now.Add(10 * time.Minute)) {
		t.Errorf("attempt expires at %s", got)
	}
	if got := login.header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("login Cache-Control = %q", got)
	}

	second := h.request(http.MethodPost, secondFactorPath, login.field(t, "login_attempt_token"), codeBody(h.code(secret)))
	if second.status != http.StatusCreated {
		t.Fatalf("second factor status %d: %s", second.status, second.body)
	}
	if got := expiry(t, second); !got.Equal(now.Add(8 * time.Hour)) {
		t.Errorf("session expires at %s", got)
	}
	read := h.request(http.MethodGet, sessionPath, second.field(t, "session_token"), "")
	if got := expiry(t, read); !got.Equal(now.Add(8 * time.Hour)) {
		t.Errorf("session reads expiry %s", got)
	}
}

func TestFunctionalLoginAcceptsEmailInAnyCase(t *testing.T) {
	h := newHarness(t)
	h.createFirstAdmin()

	res := h.request(http.MethodPost, loginPath, "", credentialsBody(t, strings.ToUpper(adminEmail), adminPassword))
	if res.status != http.StatusOK {
		t.Fatalf("status %d: %s", res.status, res.body)
	}
}

func TestFunctionalRequestsRefuseUnexpectedBodies(t *testing.T) {
	h := newHarness(t)
	h.createFirstAdmin()
	attempt := h.beginLogin()

	cases := []struct {
		name, path, bearer, body string
		status                   int
	}{
		{"unknown login field", loginPath, "", `{"email":"a@b.example","password":"long enough","role":"admin"}`, http.StatusBadRequest},
		{"malformed login", loginPath, "", `{"email":`, http.StatusBadRequest},
		{"trailing login data", loginPath, "", `{"email":"a@b.example","password":"long enough"} {}`, http.StatusBadRequest},
		{"oversized login", loginPath, "", `{"email":"` + strings.Repeat("a", 8<<10) + `"}`, http.StatusRequestEntityTooLarge},
		{"unknown code field", secondFactorPath, attempt, `{"code":"123456","user_id":"x"}`, http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := h.request(http.MethodPost, c.path, c.bearer, c.body)
			if res.status != c.status {
				t.Fatalf("status %d: %s", res.status, res.body)
			}
			res.errorCode(t)
		})
	}
}

func TestFunctionalProtectedRoutesRefuseAnythingButALiveSession(t *testing.T) {
	h := newHarness(t)
	secret := h.createFirstAdmin()
	attempt := h.beginLogin()
	session := h.request(http.MethodPost, secondFactorPath, attempt, codeBody(h.code(secret))).field(t, "session_token")
	if res := h.request(http.MethodDelete, sessionPath, session, ""); res.status != http.StatusNoContent {
		t.Fatalf("logout status %d", res.status)
	}

	for name, bearer := range map[string]string{
		"missing":   "",
		"malformed": "not-a-token",
		"attempt":   h.beginLogin(),
		"ended":     session,
	} {
		for _, method := range []string{http.MethodGet, http.MethodDelete} {
			res := h.request(method, sessionPath, bearer, "")
			if res.status != http.StatusUnauthorized {
				t.Errorf("%s %s: status %d", method, name, res.status)
			}
			if res.header.Get("WWW-Authenticate") != "Bearer" {
				t.Errorf("%s %s: no WWW-Authenticate", method, name)
			}
		}
	}
}

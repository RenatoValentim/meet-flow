package main

import (
	"net/http"
	"testing"
	"time"
)

func TestAcceptancePlatformAdminLogsInHoldsASessionAndLogsOut(t *testing.T) {
	h := newHarness(t)
	secret := h.createFirstAdmin()

	session := h.logIn(secret)

	if res := h.request(http.MethodGet, "/session", session, ""); res.status != http.StatusOK {
		t.Fatalf("session status %d: %s", res.status, res.body)
	}
	if res := h.request(http.MethodDelete, "/session", session, ""); res.status != http.StatusNoContent {
		t.Fatalf("logout status %d: %s", res.status, res.body)
	}
	if res := h.request(http.MethodGet, "/session", session, ""); res.status != http.StatusUnauthorized {
		t.Fatalf("session after logout status %d", res.status)
	}
}

func TestAcceptanceSessionLastsExactlyEightHours(t *testing.T) {
	h := newHarness(t)
	session := h.logIn(h.createFirstAdmin())

	h.clock.advance(8*time.Hour - time.Second)
	if res := h.request(http.MethodGet, "/session", session, ""); res.status != http.StatusOK {
		t.Fatalf("just before 8 hours: status %d", res.status)
	}

	h.clock.advance(time.Second)
	res := h.request(http.MethodGet, "/session", session, "")
	if res.status != http.StatusUnauthorized {
		t.Fatalf("at 8 hours: status %d", res.status)
	}
	if code := res.errorCode(t); code != "authentication_required" {
		t.Errorf("error code = %s", code)
	}
}

func TestAcceptanceLoginRequiresTheAuthenticatorCode(t *testing.T) {
	h := newHarness(t)
	h.createFirstAdmin()

	attempt := h.beginLogin()

	if res := h.request(http.MethodGet, "/session", attempt, ""); res.status != http.StatusUnauthorized {
		t.Fatalf("a password-only login reached a session endpoint: status %d", res.status)
	}
	res := h.request(http.MethodPost, "/login/second-factor", attempt, codeBody("000000"))
	if res.status != http.StatusUnauthorized {
		t.Fatalf("wrong code status %d: %s", res.status, res.body)
	}
}

func TestAcceptanceFailuresDoNotRevealWhetherTheEmailExists(t *testing.T) {
	h := newHarness(t)
	h.createFirstAdmin()

	wrongPassword := h.request(http.MethodPost, "/login", "",
		credentialsBody(t, adminEmail, "not the right passphrase"))
	unknownEmail := h.request(http.MethodPost, "/login", "",
		credentialsBody(t, "nobody@nicfilms.example", "not the right passphrase"))

	if wrongPassword.status != http.StatusUnauthorized {
		t.Fatalf("wrong password status %d", wrongPassword.status)
	}
	if unknownEmail.status != wrongPassword.status {
		t.Errorf("status differs: %d and %d", unknownEmail.status, wrongPassword.status)
	}
	if string(unknownEmail.body) != string(wrongPassword.body) {
		t.Errorf("body differs: %s and %s", unknownEmail.body, wrongPassword.body)
	}
}

func TestAcceptanceFirstPlatformAdminCanOnlyBeCreatedOnce(t *testing.T) {
	h := newHarness(t)
	h.createFirstAdmin()

	code, stdout, _ := h.command(adminPassword+"\n", commandCreateFirstPlatformAdmin, "second@nicfilms.example")

	if code == exitOK {
		t.Fatalf("a second first admin was created: %s", stdout)
	}
	res := h.request(http.MethodPost, "/login", "", credentialsBody(t, "second@nicfilms.example", adminPassword))
	if res.status != http.StatusUnauthorized {
		t.Errorf("second admin login status %d", res.status)
	}
}

func TestAcceptanceNoPublicOperationCreatesAPlatformAdmin(t *testing.T) {
	h := newHarness(t)

	for _, path := range []string{"/platform-admins", "/users", "/signup", "/register"} {
		res := h.request(http.MethodPost, path, "", credentialsBody(t, adminEmail, adminPassword))
		if res.status != http.StatusNotFound {
			t.Errorf("POST %s status %d", path, res.status)
		}
	}
	res := h.request(http.MethodPost, "/login", "", credentialsBody(t, adminEmail, adminPassword))
	if res.status != http.StatusUnauthorized {
		t.Errorf("login after public attempts: status %d", res.status)
	}
}

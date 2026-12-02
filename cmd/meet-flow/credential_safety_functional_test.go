package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestFunctionalLogsCarryNoCredentialsOrPersonalData(t *testing.T) {
	h := newHarness(t)
	secret := h.createFirstAdmin()
	code := h.code(secret)
	attempt := h.beginLogin()
	sessionResponse := h.request(http.MethodPost, secondFactorPath, attempt, codeBody(code))
	session := sessionResponse.field(t, "session_token")
	h.request(http.MethodGet, sessionPath, session, "")
	h.request(http.MethodPost, loginPath, "", credentialsBody(t, "nobody@nicfilms.example", "another passphrase"))

	logs := h.logs.String()
	if !strings.Contains(logs, "POST /login") {
		t.Fatalf("requests were not logged: %s", logs)
	}
	for _, sensitive := range []string{adminEmail, "nobody@nicfilms.example", adminPassword, "another passphrase", attempt, session, code} {
		if strings.Contains(logs, sensitive) {
			t.Errorf("logs contain %q", sensitive)
		}
	}
}

func TestFunctionalDatabaseHoldsNoRawCredentials(t *testing.T) {
	h := newHarness(t)
	secret := h.createFirstAdmin()
	attempt := h.beginLogin()
	pending := h.beginLogin()
	session := h.request(http.MethodPost, secondFactorPath, attempt, codeBody(h.code(secret))).field(t, "session_token")

	var dump string
	err := h.pool.QueryRow(context.Background(), `SELECT
		(SELECT string_agg(u::text, ' ') FROM users u) || ' ' ||
		(SELECT string_agg(a::text, ' ') FROM login_attempts a) || ' ' ||
		(SELECT string_agg(s::text, ' ') FROM sessions s) || ' ' ||
		(SELECT string_agg(encode(sealed_second_factor_secret, 'escape'), ' ') FROM users)`).Scan(&dump)
	if err != nil {
		t.Fatalf("dump: %v", err)
	}
	for _, sensitive := range []string{adminPassword, pending, session, string(secret)} {
		if strings.Contains(dump, sensitive) {
			t.Errorf("database holds %q", sensitive)
		}
	}
	if !strings.Contains(dump, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Error("password is not stored as Argon2id with the approved parameters")
	}
}

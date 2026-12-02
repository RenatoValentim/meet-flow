package main

import (
	"net/http"
	"testing"
	"time"
)

func (m *member) wrongLogin(t *testing.T, email string) apiResponse {
	t.Helper()
	return m.h.request(http.MethodPost, "/login", "", credentialsBody(t, email, "not the passphrase 1"))
}

func requireLimited(t *testing.T, name string, res apiResponse) {
	t.Helper()
	if res.status != http.StatusTooManyRequests || res.errorCode(t) != "too_many_attempts" || res.header.Get("Retry-After") == "" {
		t.Fatalf("%s: %d %s", name, res.status, res.body)
	}
}

func TestAcceptanceLoginGuessingIsLimitedAlikeForKnownAndUnknownEmails(t *testing.T) {
	m := newMember(t)
	for _, email := range []string{memberEmail, "ninguem@exemplo.example"} {
		for range 5 {
			if res := m.wrongLogin(t, email); res.status != http.StatusUnauthorized {
				t.Fatalf("%s wrong login: %d %s", email, res.status, res.body)
			}
		}
		requireLimited(t, email, m.wrongLogin(t, email))
	}
	m.h.clock.advance(15 * time.Minute)
	if res := m.logIn(t); res.status != http.StatusCreated {
		t.Fatalf("a legitimate User did not recover after the window: %d %s", res.status, res.body)
	}
}

func TestAcceptanceRepeatedSecondFactorFailuresAlertTheUserAndWait(t *testing.T) {
	m := newMember(t)
	for range 2 {
		begin := m.h.request(http.MethodPost, "/login", "", credentialsBody(t, memberEmail, strongPassword))
		for range 5 {
			m.h.request(http.MethodPost, "/login/second-factor", begin.field(t, "login_attempt_token"), codeBody("000000"))
		}
	}
	if alerts := m.h.mail.secondFactorAlerts(); len(alerts) != 1 || alerts[0].To != memberEmail {
		t.Fatalf("second factor alerts %+v", alerts)
	}
	begin := m.h.request(http.MethodPost, "/login", "", credentialsBody(t, memberEmail, strongPassword))
	m.h.clock.advance(totpStep)
	requireLimited(t, "second factor", m.h.request(http.MethodPost, "/login/second-factor", begin.field(t, "login_attempt_token"),
		codeBody(m.h.code(m.secret))))
}

func TestAcceptanceRecoveryRequestsAreLimitedPerEmail(t *testing.T) {
	m := newMember(t)
	for _, email := range []string{memberEmail, "ninguem@exemplo.example"} {
		for range 3 {
			if res := m.requestRecovery(email); res.status != http.StatusAccepted {
				t.Fatalf("%s request: %d %s", email, res.status, res.body)
			}
		}
		requireLimited(t, email, m.requestRecovery(email))
	}
}

func TestAcceptanceAnInviterSendsAtMostThirtyInvitationsAnHour(t *testing.T) {
	m := newMember(t)
	admin := m.logIn(t).field(t, "session_token")
	health := m.departments(http.MethodPost, admin, "", departmentHealth).field(t, "id")
	for i := range 30 {
		email := "pessoa" + string(rune('a'+i%26)) + string(rune('a'+i/26)) + "@exemplo.example"
		if res := m.inviteTo(admin, health, email, "collaborator"); res.status != http.StatusCreated {
			t.Fatalf("invitation %d: %d %s", i, res.status, res.body)
		}
	}
	requireLimited(t, "31st invitation", m.inviteTo(admin, health, "extra@exemplo.example", "collaborator"))
}

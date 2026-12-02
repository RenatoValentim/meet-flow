package main

import (
	"net/http"
	"testing"
	"time"
)

const (
	recoveryPath = "/password-recovery"
	newPassword  = "a brand new passphrase 7"
)

func (m *member) requestRecovery(email string) apiResponse {
	return m.h.request(http.MethodPost, recoveryPath, "", `{"email":"`+email+`"}`)
}

func (m *member) completeRecovery(token, password, code string) apiResponse {
	return m.h.request(http.MethodPost, recoveryPath+"/"+token, "", `{"password":"`+password+`","code":"`+code+`"}`)
}

func TestAcceptanceAUserRecoversAForgottenPasswordWithTheirSecondFactor(t *testing.T) {
	m := newMember(t)
	open := m.logIn(t).field(t, "session_token")
	other := m.joinAnotherOrganization(t, "Secretaria de Saúde")
	m.choose(open, other)

	if res := m.requestRecovery(memberEmail); res.status != http.StatusAccepted {
		t.Fatalf("request: %d %s", res.status, res.body)
	}
	sent := m.h.mail.lastRecovery()
	token := tokenFromLink(sent.Link)
	for range 2 {
		if res := m.h.request(http.MethodGet, recoveryPath+"/"+token, "", ""); res.status != http.StatusOK {
			t.Fatalf("opening the link must consume nothing: %d %s", res.status, res.body)
		}
	}
	if res := m.completeRecovery(token, newPassword, "000000"); res.status != http.StatusUnauthorized {
		t.Fatalf("wrong second factor: %d %s", res.status, res.body)
	}
	m.h.clock.advance(totpStep)
	if res := m.completeRecovery(token, newPassword, m.h.code(m.secret)); res.status != http.StatusNoContent {
		t.Fatalf("complete: %d %s", res.status, res.body)
	}

	if res := m.h.request(http.MethodGet, "/session", open, ""); res.status != http.StatusUnauthorized {
		t.Fatalf("a session survived the password change: %d", res.status)
	}
	if res := m.h.request(http.MethodGet, "/session", m.platform, ""); res.status != http.StatusOK {
		t.Fatalf("another User's session ended: %d", res.status)
	}
	if notices := m.h.mail.passwordChanges(); len(notices) != 1 || notices[0].To != memberEmail {
		t.Fatalf("password change notices %+v", notices)
	}
	if res := m.completeRecovery(token, "another passphrase 99", m.h.code(m.secret)); res.status != http.StatusGone {
		t.Fatalf("the link worked twice: %d %s", res.status, res.body)
	}
	m.h.clock.advance(totpStep)
	begin := m.h.request(http.MethodPost, "/login", "", credentialsBody(t, memberEmail, newPassword))
	if begin.status != http.StatusOK {
		t.Fatalf("login with the new password: %d %s", begin.status, begin.body)
	}
}

func TestAcceptanceRecoveryAnswersTheSameForUnknownAndDormantEmails(t *testing.T) {
	m := newMember(t)
	known := m.requestRecovery(memberEmail)
	sentBefore := m.h.mail.recoveryCount()

	unknown := m.requestRecovery("ninguem@exemplo.example")
	m.suspendIn(t, m.organization)
	dormant := m.requestRecovery(memberEmail)

	for name, res := range map[string]apiResponse{"unknown": unknown, "dormant": dormant} {
		if res.status != known.status || string(res.body) != string(known.body) {
			t.Errorf("%s: %d %s, known %d %s", name, res.status, res.body, known.status, known.body)
		}
	}
	if m.h.mail.recoveryCount() != sentBefore {
		t.Fatal("a recovery email went to an unknown or Dormant User")
	}
}

func TestAcceptanceARecoveryLinkLastsThirtyMinutes(t *testing.T) {
	m := newMember(t)
	m.requestRecovery(memberEmail)
	token := tokenFromLink(m.h.mail.lastRecovery().Link)

	m.h.clock.advance(30 * time.Minute)

	if res := m.h.request(http.MethodGet, recoveryPath+"/"+token, "", ""); res.status != http.StatusGone {
		t.Fatalf("an expired link: %d %s", res.status, res.body)
	}
}

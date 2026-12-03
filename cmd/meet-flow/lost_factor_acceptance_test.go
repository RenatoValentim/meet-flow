package main

import (
	"net/http"
	"testing"
	"time"
)

const (
	adminHold   = 24 * time.Hour
	newFactor   = "/new-second-factor"
	contactMail = "contact@exemplo.example"
)

func (m *member) replaceLostFactor(t *testing.T) []byte {
	t.Helper()
	m.requestRecovery(memberEmail)
	token := tokenFromLink(m.h.mail.lastRecovery().Link)
	email := m.h.request(http.MethodPost, recoveryPath+"/"+token+newFactor, "",
		`{"password":"`+newPassword+`","second_factor":"email_code"}`)
	if email.status != http.StatusConflict || email.errorCode(t) != "admin_needs_authenticator" {
		t.Fatalf("an admin moved to email codes: %d %s", email.status, email.body)
	}
	staged := m.h.request(http.MethodPost, recoveryPath+"/"+token+newFactor, "",
		`{"password":"`+newPassword+`","second_factor":"authenticator_app"}`)
	if staged.status != http.StatusOK {
		t.Fatalf("stage a new authenticator: %d %s", staged.status, staged.body)
	}
	secret := secretFromOutput(t, staged.field(t, "authenticator_uri"))
	confirm := m.h.request(http.MethodPost, recoveryPath+"/"+token+newFactor+"/confirmation", "", codeBody(m.h.code(secret)))
	if confirm.status != http.StatusNoContent {
		t.Fatalf("confirm the new authenticator: %d %s", confirm.status, confirm.body)
	}
	m.secret = secret
	return secret
}

func (m *member) logInWithNewPassword(t *testing.T) string {
	t.Helper()
	m.h.clock.advance(totpStep)
	begin := m.h.request(http.MethodPost, "/login", "", credentialsBody(t, memberEmail, newPassword))
	if begin.status != http.StatusOK {
		t.Fatalf("login: %d %s", begin.status, begin.body)
	}
	done := m.h.request(http.MethodPost, "/login/second-factor", begin.field(t, "login_attempt_token"), codeBody(m.h.code(m.secret)))
	if done.status != http.StatusCreated {
		t.Fatalf("second factor: %d %s", done.status, done.body)
	}
	return done.field(t, "session_token")
}

func TestAcceptanceAnAdminWhoLostTheirAppWaitsADayForAdminPowers(t *testing.T) {
	m := newMember(t)
	m.adminOfAnotherOrganization(t)
	m.replaceLostFactor(t)

	session := m.logInWithNewPassword(t)
	if status := m.profileStatus(session); status != http.StatusOK {
		t.Fatalf("normal access after recovery: %d", status)
	}
	held := m.departments(http.MethodPost, session, "", departmentHealth)
	if held.status != http.StatusForbidden || held.errorCode(t) != "admin_recovery_hold" {
		t.Fatalf("admin power during the hold: %d %s", held.status, held.body)
	}
	notices := m.h.mail.holdNotices()
	if len(notices) != 1 || notices[0].To != contactMail || notices[0].Organization != "Prefeitura de Exemplo" {
		t.Fatalf("hold notices %+v", notices)
	}

	m.h.clock.advance(adminHold)
	if res := m.departments(http.MethodPost, session, "", departmentHealth); res.status != http.StatusCreated {
		t.Fatalf("admin power after the hold: %d %s", res.status, res.body)
	}
	if m.adminAuditCount(t, "admin_recovery_hold_started") != 1 {
		t.Fatal("the hold left no Audit Record")
	}
}

func TestAcceptanceCancellingAnAdminRecoveryHoldSuspendsTheMembership(t *testing.T) {
	m := newMember(t)
	m.replaceLostFactor(t)
	session := m.logInWithNewPassword(t)
	cancel := tokenFromLink(m.h.mail.holdNotices()[0].CancelLink)

	if res := m.h.request(http.MethodGet, "/admin-recovery-holds/"+cancel, "", ""); res.status != http.StatusOK {
		t.Fatalf("opening the cancel link must consume nothing: %d %s", res.status, res.body)
	}
	if res := m.h.request(http.MethodPost, "/admin-recovery-holds/"+cancel+"/cancellation", "", ""); res.status != http.StatusNoContent {
		t.Fatalf("cancel: %d %s", res.status, res.body)
	}

	if status := m.profileStatus(session); status != http.StatusUnauthorized {
		t.Fatalf("access after cancellation: %d", status)
	}
	if res := m.h.request(http.MethodPost, "/admin-recovery-holds/"+cancel+"/cancellation", "", ""); res.status != http.StatusGone {
		t.Fatalf("cancel twice: %d %s", res.status, res.body)
	}
	if m.adminAuditCount(t, "admin_recovery_hold_cancelled") != 1 {
		t.Fatal("the cancellation left no Audit Record")
	}
}

func TestAcceptanceAHoldNoticeGoesToTheContactInEffect(t *testing.T) {
	m := newMember(t)
	res := m.h.request(http.MethodPut, organizationURL+m.organization+"/contact", m.platform, `{"email":"`+newContact+`"}`)
	if res.status != http.StatusAccepted {
		t.Fatalf("change contact: %d %s", res.status, res.body)
	}
	m.h.clock.advance(contactChange)

	m.replaceLostFactor(t)

	if notices := m.h.mail.holdNotices(); len(notices) != 1 || notices[0].To != newContact {
		t.Fatalf("hold notices %+v", notices)
	}
}

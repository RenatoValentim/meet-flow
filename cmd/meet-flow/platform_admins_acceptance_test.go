package main

import (
	"encoding/json"
	"net/http"
	"testing"
)

const secondPlatformAdmin = "segundo@nicfilms.example"

type platformAdmin struct {
	session string
	secret  []byte
	userID  string
}

func (m *member) addPlatformAdmin(t *testing.T) platformAdmin {
	t.Helper()
	if res := m.h.request(http.MethodPost, "/platform/admins", m.platform, `{"email":"`+secondPlatformAdmin+`"}`); res.status != http.StatusAccepted {
		t.Fatalf("invite platform admin: %d %s", res.status, res.body)
	}
	token := tokenFromLink(m.h.mail.lastPlatformInvitation().Link)
	account := m.h.request(http.MethodPost, "/platform-admin-invitations/"+token+"/account", "", `{"password":"`+strongPassword+`"}`)
	if account.status != http.StatusOK {
		t.Fatalf("set up platform admin: %d %s", account.status, account.body)
	}
	secret := secretFromOutput(t, account.field(t, "authenticator_uri"))
	if res := m.h.request(http.MethodPost, "/platform-admin-invitations/"+token+"/acceptance", "", codeBody(m.h.code(secret))); res.status != http.StatusCreated {
		t.Fatalf("accept platform admin: %d %s", res.status, res.body)
	}
	m.h.clock.advance(totpStep)
	begin := m.h.request(http.MethodPost, "/login", "", credentialsBody(t, secondPlatformAdmin, strongPassword))
	done := m.h.request(http.MethodPost, "/login/second-factor", begin.field(t, "login_attempt_token"), codeBody(m.h.code(secret)))
	if done.status != http.StatusCreated {
		t.Fatalf("log in the new platform admin: %d %s", done.status, done.body)
	}
	return platformAdmin{session: done.field(t, "session_token"), secret: secret, userID: m.platformAdminID(t, secondPlatformAdmin)}
}

func (m *member) platformAdminID(t *testing.T, email string) string {
	t.Helper()
	res := m.h.request(http.MethodGet, "/platform/admins", m.platform, "")
	var view struct {
		PlatformAdmins []struct {
			UserID string `json:"user_id"`
			Email  string `json:"email"`
		} `json:"platform_admins"`
	}
	if res.status != http.StatusOK || json.Unmarshal(res.body, &view) != nil {
		t.Fatalf("list platform admins: %d %s", res.status, res.body)
	}
	for _, admin := range view.PlatformAdmins {
		if admin.Email == email {
			return admin.UserID
		}
	}
	t.Fatalf("%s is not listed: %s", email, res.body)
	return ""
}

func (m *member) lostFactorOf(email string) (string, apiResponse) {
	m.h.request(http.MethodPost, recoveryPath, "", `{"email":"`+email+`"}`)
	token := tokenFromLink(m.h.mail.lastRecovery().Link)
	return token, m.h.request(http.MethodPost, recoveryPath+"/"+token+newFactor, "",
		`{"password":"`+newPassword+`","second_factor":"authenticator_app"}`)
}

func TestAcceptanceOnlyAPlatformAdminCreatesAnotherWhoUsesAnAuthenticator(t *testing.T) {
	m := newMember(t)
	admin := m.logIn(t).field(t, "session_token")
	if res := m.h.request(http.MethodPost, "/platform/admins", admin, `{"email":"x@nicfilms.example"}`); res.status != http.StatusForbidden {
		t.Fatalf("an Organization Admin created a Platform Admin: %d %s", res.status, res.body)
	}

	second := m.addPlatformAdmin(t)

	if res := m.h.request(http.MethodPost, "/organizations", second.session, newOrganizationBody); res.status != http.StatusCreated {
		t.Fatalf("the new Platform Admin cannot act: %d %s", res.status, res.body)
	}
	if m.platformAuditActions(t, "platform_admin_invited") != 1 {
		t.Fatal("the Platform Admin invitation left no Audit Record")
	}
}

func TestAcceptanceAnotherPlatformAdminAuthorizesALostFactorRecovery(t *testing.T) {
	m := newMember(t)
	second := m.addPlatformAdmin(t)

	if _, res := m.lostFactorOf(secondPlatformAdmin); res.status != http.StatusForbidden || res.errorCode(t) != "recovery_authorization_required" {
		t.Fatalf("unauthorized platform recovery: %d %s", res.status, res.body)
	}
	self := m.h.request(http.MethodPost, "/platform/admins/"+second.userID+"/recovery-authorization", second.session, "")
	if self.status != http.StatusForbidden {
		t.Fatalf("a Platform Admin authorized their own recovery: %d %s", self.status, self.body)
	}
	if res := m.h.request(http.MethodPost, "/platform/admins/"+second.userID+"/recovery-authorization", m.platform, ""); res.status != http.StatusNoContent {
		t.Fatalf("authorize: %d %s", res.status, res.body)
	}
	token, res := m.lostFactorOf(secondPlatformAdmin)
	if res.status != http.StatusOK {
		t.Fatalf("authorized recovery: %d %s", res.status, res.body)
	}
	secret := secretFromOutput(t, res.field(t, "authenticator_uri"))
	if res := m.h.request(http.MethodPost, recoveryPath+"/"+token+newFactor+"/confirmation", "", codeBody(m.h.code(secret))); res.status != http.StatusNoContent {
		t.Fatalf("confirm: %d %s", res.status, res.body)
	}
}

func TestAcceptanceASolePlatformAdminCannotRecoverALostFactorInTheApplication(t *testing.T) {
	m := newMember(t)

	if _, res := m.lostFactorOf(adminEmail); res.status != http.StatusForbidden || res.errorCode(t) != "recovery_authorization_required" {
		t.Fatalf("sole platform admin recovery: %d %s", res.status, res.body)
	}
}

func (m *member) platformAuditActions(t *testing.T, action string) int {
	t.Helper()
	res := m.h.request(http.MethodGet, "/platform/audit-records", m.platform, "")
	var view struct {
		AuditRecords []struct {
			Action string `json:"action"`
		} `json:"audit_records"`
	}
	if res.status != http.StatusOK || json.Unmarshal(res.body, &view) != nil {
		t.Fatalf("platform audit records: %d %s", res.status, res.body)
	}
	count := 0
	for _, record := range view.AuditRecords {
		if record.Action == action {
			count++
		}
	}
	return count
}

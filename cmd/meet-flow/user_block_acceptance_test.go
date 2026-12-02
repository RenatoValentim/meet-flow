package main

import (
	"net/http"
	"testing"
)

func (m *member) setBlock(session, email string, blocked bool) apiResponse {
	body := `{"email":"` + email + `","blocked":false}`
	if blocked {
		body = `{"email":"` + email + `","blocked":true}`
	}
	return m.h.request(http.MethodPut, "/platform/blocks", session, body)
}

func TestAcceptanceAPlatformAdminBlocksAUserEverywhereUntilLifted(t *testing.T) {
	m := newMember(t)
	session := m.logIn(t).field(t, "session_token")
	second := m.joinAnotherOrganization(t, "Secretaria de Saúde")

	if res := m.setBlock(session, "first.admin@nicfilms.example", true); res.status != http.StatusForbidden {
		t.Fatalf("an Organization Admin blocked someone: %d %s", res.status, res.body)
	}
	if res := m.setBlock(m.platform, memberEmail, true); res.status != http.StatusNoContent {
		t.Fatalf("block: %d %s", res.status, res.body)
	}

	if res := m.h.request(http.MethodGet, "/session", session, ""); res.status != http.StatusUnauthorized {
		t.Fatalf("a blocked User's session survived: %d", res.status)
	}
	m.h.clock.advance(totpStep)
	blocked := m.h.request(http.MethodPost, "/login", "", credentialsBody(t, memberEmail, strongPassword))
	wrong := m.h.request(http.MethodPost, "/login", "", credentialsBody(t, memberEmail, "not the passphrase 1"))
	if blocked.status != http.StatusUnauthorized || string(blocked.body) != string(wrong.body) {
		t.Fatalf("a blocked User logged in: %d %s", blocked.status, blocked.body)
	}

	if res := m.setBlock(m.platform, memberEmail, false); res.status != http.StatusNoContent {
		t.Fatalf("lift: %d %s", res.status, res.body)
	}
	lifted := m.logIn(t).field(t, "session_token")
	if got := sessionOrganizations(t, m.h.request(http.MethodGet, "/session", lifted, "")); len(got) != 2 || got[1].ID != second {
		t.Fatalf("Memberships after the block was lifted: %v", got)
	}
	if m.platformAuditActions(t, "user_blocked") != 1 || m.platformAuditActions(t, "user_unblocked") != 1 {
		t.Fatal("blocking and lifting must leave Audit Records")
	}
	if m.adminAuditCount(t, "user_blocked") != 0 {
		t.Fatal("an Organization's Audit Records reveal the platform block")
	}
}

func TestAcceptanceBlockingAnUnknownEmailIsReported(t *testing.T) {
	m := newMember(t)

	if res := m.setBlock(m.platform, "ninguem@exemplo.example", true); res.status != http.StatusNotFound {
		t.Fatalf("block an unknown email: %d %s", res.status, res.body)
	}
	if res := m.setBlock(m.platform, adminEmail, true); res.status != http.StatusConflict {
		t.Fatalf("a Platform Admin blocked themselves: %d %s", res.status, res.body)
	}
}

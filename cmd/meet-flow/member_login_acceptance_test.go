package main

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	memberEmail     = "first.admin@exemplo.example"
	totpStep        = 30 * time.Second
	memberLifetime  = 30 * 24 * time.Hour
	activeOrgField  = "active_organization_id"
	chooseOrgPath   = "/session/active-organization"
	organizationURL = "/organizations/"
)

func TestAcceptanceAUserWithOneOrganizationEntersItDirectly(t *testing.T) {
	m := newMember(t)

	login := m.logIn(t)
	session := login.field(t, "session_token")

	if got := login.field(t, activeOrgField); got != m.organization {
		t.Fatalf("active organization %s, want %s", got, m.organization)
	}
	read := m.read(session, m.organization)
	if read.status != http.StatusOK || read.field(t, "name") != "Prefeitura de Exemplo" {
		t.Fatalf("read own organization: %d %s", read.status, read.body)
	}
}

func TestAcceptanceAUserSessionLastsExactlyThirtyDays(t *testing.T) {
	m := newMember(t)
	session := m.logIn(t).field(t, "session_token")

	m.h.clock.advance(memberLifetime - time.Second)
	if res := m.h.request(http.MethodGet, "/session", session, ""); res.status != http.StatusOK {
		t.Fatalf("just before 30 days: status %d %s", res.status, res.body)
	}
	m.h.clock.advance(time.Second)
	if res := m.h.request(http.MethodGet, "/session", session, ""); res.status != http.StatusUnauthorized {
		t.Fatalf("at 30 days: status %d", res.status)
	}
}

func TestAcceptanceAUserEndsTheirSession(t *testing.T) {
	m := newMember(t)
	session := m.logIn(t).field(t, "session_token")

	if res := m.h.request(http.MethodDelete, "/session", session, ""); res.status != http.StatusNoContent {
		t.Fatalf("logout: %d %s", res.status, res.body)
	}
	if res := m.read(session, m.organization); res.status != http.StatusUnauthorized {
		t.Fatalf("read after logout: %d", res.status)
	}
}

func TestAcceptanceAUserWithSeveralOrganizationsChoosesAndSwitches(t *testing.T) {
	m := newMember(t)
	second := m.joinAnotherOrganization(t, "Secretaria de Saúde")
	login := m.logIn(t)
	session := login.field(t, "session_token")
	if containsField(login.body, activeOrgField) {
		t.Fatalf("an organization was chosen for the user: %s", login.body)
	}

	listed := m.h.request(http.MethodGet, "/session", session, "")
	want := []organizationChoice{{m.organization, "Prefeitura de Exemplo"}, {second, "Secretaria de Saúde"}}
	if got := sessionOrganizations(t, listed); !slices.Equal(got, want) {
		t.Fatalf("listed organizations %v, want %v in name order", got, want)
	}
	if res := m.read(session, m.organization); res.status != http.StatusConflict || res.errorCode(t) != "active_organization_required" {
		t.Fatalf("read before choosing: %d %s", res.status, res.body)
	}

	if res := m.choose(session, m.organization); res.status != http.StatusOK || res.field(t, activeOrgField) != m.organization {
		t.Fatalf("choose first: %d %s", res.status, res.body)
	}
	if res := m.read(session, second); res.status != http.StatusNotFound {
		t.Fatalf("read the other while in the first: %d", res.status)
	}
	if res := m.choose(session, second); res.status != http.StatusOK {
		t.Fatalf("switch: %d %s", res.status, res.body)
	}
	if res := m.read(session, second); res.status != http.StatusOK || res.field(t, "name") != "Secretaria de Saúde" {
		t.Fatalf("read after switching: %d %s", res.status, res.body)
	}
	if res := m.read(session, m.organization); res.status != http.StatusNotFound {
		t.Fatalf("read the first after switching: %d", res.status)
	}
	m.suspendIn(t, second)
	if res := m.h.request(http.MethodGet, "/session", session, ""); res.status != http.StatusOK || containsField(res.body, activeOrgField) {
		t.Fatalf("session after suspension in the active organization: %d %s", res.status, res.body)
	}
	if res := m.read(session, second); res.status != http.StatusConflict {
		t.Fatalf("read after suspension: %d %s", res.status, res.body)
	}
}

func TestAcceptanceAnotherOrganizationIsIndistinguishableFromOneThatDoesNotExist(t *testing.T) {
	m := newMember(t)
	session := m.logIn(t).field(t, "session_token")
	other, missing := m.otherOrganization(t), uuid.NewString()

	readOther, readMissing := m.read(session, other), m.read(session, missing)
	chooseOther, chooseMissing := m.choose(session, other), m.choose(session, missing)

	if readOther.status != http.StatusNotFound || string(readOther.body) != string(readMissing.body) {
		t.Errorf("read other %d %s, missing %d %s", readOther.status, readOther.body, readMissing.status, readMissing.body)
	}
	if chooseOther.status != http.StatusNotFound || string(chooseOther.body) != string(chooseMissing.body) {
		t.Errorf("choose other %d %s, missing %d %s", chooseOther.status, chooseOther.body, chooseMissing.status, chooseMissing.body)
	}
	if res := m.read(session, m.organization); res.status != http.StatusOK {
		t.Errorf("a refused choice changed the active organization: %d", res.status)
	}
}

func TestAcceptanceADormantUserIsAnsweredLikeAWrongPassword(t *testing.T) {
	m := newMember(t)
	session := m.logIn(t).field(t, "session_token")
	m.h.sessionOfOrdinaryUser()
	m.suspendIn(t, m.organization)

	dormant := m.h.request(http.MethodPost, "/login", "", credentialsBody(t, memberEmail, strongPassword))
	wrong := m.h.request(http.MethodPost, "/login", "", credentialsBody(t, memberEmail, "not the passphrase 1"))

	if dormant.status != http.StatusUnauthorized || string(dormant.body) != string(wrong.body) {
		t.Fatalf("dormant %d %s, wrong password %d %s", dormant.status, dormant.body, wrong.status, wrong.body)
	}
	if res := m.h.request(http.MethodGet, "/session", session, ""); res.status != http.StatusUnauthorized {
		t.Fatalf("the open session survived the suspension: %d", res.status)
	}
}

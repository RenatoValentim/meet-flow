package main

import (
	"net/http"
	"strings"
	"testing"
)

func (m *member) setOrganizationStatus(session, organization, status string) apiResponse {
	return m.h.request(http.MethodPut, organizationURL+organization+"/status", session, `{"status":"`+status+`"}`)
}

func TestAcceptanceASuspendedOrganizationLosesAccessUntilReactivated(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m
	second := m.joinAnotherOrganization(t, "Secretaria de Saúde")

	if res := m.setOrganizationStatus(s.admin, m.organization, "suspended"); res.status != http.StatusForbidden {
		t.Fatalf("an Organization Admin suspended their Organization: %d %s", res.status, res.body)
	}
	if res := m.setOrganizationStatus(m.platform, m.organization, "suspended"); res.status != http.StatusOK {
		t.Fatalf("suspend: %d %s", res.status, res.body)
	}

	if status := m.profileStatus(s.collaborator.session); status != http.StatusUnauthorized {
		t.Fatalf("a member of only the Suspended Organization kept access: %d", status)
	}
	if res := m.h.request(http.MethodGet, "/session", s.admin, ""); res.status != http.StatusOK || containsField(res.body, activeOrgField) {
		t.Fatalf("the admin's session after suspension: %d %s", res.status, res.body)
	}
	if got := sessionOrganizations(t, m.h.request(http.MethodGet, "/session", s.admin, "")); len(got) != 1 || got[0].ID != second {
		t.Fatalf("other Organizations must stay usable: %v", got)
	}

	if res := m.setOrganizationStatus(m.platform, m.organization, "active"); res.status != http.StatusOK {
		t.Fatalf("reactivate: %d %s", res.status, res.body)
	}
	if status := m.profileStatus(s.collaborator.session); status != http.StatusOK {
		t.Fatalf("access after reactivation: %d", status)
	}
	if roles := m.peopleRoles(t, s.manager.session, s.health); len(roles) != 3 {
		t.Fatalf("reactivation must restore every Department Assignment: %v", roles)
	}
	audits := m.h.request(http.MethodGet, "/platform/audit-records", m.platform, "")
	if !strings.Contains(string(audits.body), "organization_suspended") || !strings.Contains(string(audits.body), "organization_reactivated") {
		t.Fatalf("platform audit records: %s", audits.body)
	}
}

func TestAcceptanceOnlyAnActiveOrganizationCanBeSuspended(t *testing.T) {
	m := newMember(t)
	pending := m.h.request(http.MethodPost, "/organizations", m.platform, newOrganizationBody).field(t, "id")

	if res := m.setOrganizationStatus(m.platform, pending, "suspended"); res.status != http.StatusConflict {
		t.Fatalf("suspend a Pending Organization: %d %s", res.status, res.body)
	}
	if res := m.setOrganizationStatus(m.platform, m.organization, "active"); res.status != http.StatusConflict {
		t.Fatalf("reactivate an Active Organization: %d %s", res.status, res.body)
	}
	if res := m.setOrganizationStatus(m.platform, m.organization, "deleted"); res.status != http.StatusBadRequest {
		t.Fatalf("unknown status: %d %s", res.status, res.body)
	}
}

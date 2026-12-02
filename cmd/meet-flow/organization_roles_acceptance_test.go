package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

const recentFactor = 15 * time.Minute

func (m *member) setOrganizationRole(session, membership, role string) apiResponse {
	return m.h.request(http.MethodPut, organizationURL+m.organization+"/memberships/"+membership+"/organization-role",
		session, `{"role":"`+role+`"}`)
}

func (m *member) auditActions(t *testing.T, session string) (int, []string) {
	t.Helper()
	res := m.h.request(http.MethodGet, organizationURL+m.organization+"/audit-records", session, "")
	var view struct {
		AuditRecords []struct {
			Action         string `json:"action"`
			OrganizationID string `json:"organization_id"`
		} `json:"audit_records"`
	}
	if res.status != http.StatusOK {
		return res.status, nil
	}
	if err := json.Unmarshal(res.body, &view); err != nil {
		t.Fatalf("decode audit records: %v", err)
	}
	actions := make([]string, 0, len(view.AuditRecords))
	for _, record := range view.AuditRecords {
		if record.OrganizationID != m.organization {
			t.Fatalf("a record of another Organization: %s", res.body)
		}
		actions = append(actions, record.Action)
	}
	return res.status, actions
}

func TestAcceptanceAnAdminGrantsOrganizationRolesWithARecentSecondFactor(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m
	auditor := m.personIn(t, "auditora@exemplo.example", "", "")

	if res := m.setOrganizationRole(s.admin, auditor.membership, "organization_auditor"); res.status != http.StatusOK {
		t.Fatalf("grant auditor: %d %s", res.status, res.body)
	}
	if res := m.setOrganizationRole(s.admin, s.collaborator.membership, "organization_auditor"); res.status != http.StatusConflict ||
		res.errorCode(t) != "auditor_holds_no_department" {
		t.Fatalf("auditor with a Department: %d %s", res.status, res.body)
	}
	if res := m.assign(s.admin, s.health, auditor.membership, "department_reader"); res.status != http.StatusConflict {
		t.Fatalf("an auditor was placed in a Department: %d %s", res.status, res.body)
	}

	m.h.clock.advance(recentFactor + time.Second)
	stale := m.setOrganizationRole(s.admin, s.manager.membership, "organization_admin")
	if stale.status != http.StatusForbidden || stale.errorCode(t) != "recent_second_factor_required" {
		t.Fatalf("stale second factor: %d %s", stale.status, stale.body)
	}
	fresh := m.logIn(t).field(t, "session_token")
	if res := m.setOrganizationRole(fresh, auditor.membership, ""); res.status != http.StatusOK {
		t.Fatalf("remove auditor: %d %s", res.status, res.body)
	}
	if m.adminAuditCount(t, "organization_role_changed") != 2 {
		t.Fatal("role changes must leave Audit Records")
	}
}

func TestAcceptanceAnAuditorReadsButChangesNothing(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m
	auditor := m.personIn(t, "auditora@exemplo.example", "", "")
	m.setOrganizationRole(s.admin, auditor.membership, "organization_auditor")

	status, actions := m.auditActions(t, auditor.session)
	if status != http.StatusOK || len(actions) < 3 {
		t.Fatalf("auditor reads audit records: %d %v", status, actions)
	}
	if roles := m.peopleRoles(t, auditor.session, s.health); len(roles) != 3 {
		t.Fatalf("auditor reads a Department's people: %v", roles)
	}
	attempts := map[string]apiResponse{
		"invite":   m.inviteTo(auditor.session, s.health, "x@exemplo.example", "collaborator"),
		"assign":   m.assign(auditor.session, s.health, s.collaborator.membership, "department_reader"),
		"remove":   m.unassign(auditor.session, s.health, s.collaborator.membership),
		"role":     m.setOrganizationRole(auditor.session, s.collaborator.membership, "organization_admin"),
		"settings": m.h.request(http.MethodPut, organizationURL+m.organization, auditor.session, `{"name":"X","time_zone":"UTC"}`),
	}
	for name, res := range attempts {
		if res.status != http.StatusForbidden {
			t.Errorf("auditor %s: %d %s", name, res.status, res.body)
		}
	}
	if status, _ := m.auditActions(t, s.collaborator.session); status != http.StatusForbidden {
		t.Fatalf("a collaborator read audit records: %d", status)
	}
}

func TestAcceptanceAnAdminWithEmailCodesMustEnrolAnAuthenticatorApp(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m
	m.useEmailCodes(t, memberEmail)

	blocked := m.departments(http.MethodPost, s.admin, "", `{"name":"Obras"}`)
	if blocked.status != http.StatusForbidden || blocked.errorCode(t) != "authenticator_required" {
		t.Fatalf("admin power with email codes: %d %s", blocked.status, blocked.body)
	}

	uri := m.h.request(http.MethodPost, "/session/authenticator", s.admin, "")
	if uri.status != http.StatusOK {
		t.Fatalf("start enrolment: %d %s", uri.status, uri.body)
	}
	secret := secretFromOutput(t, uri.field(t, "authenticator_uri"))
	if res := m.h.request(http.MethodPost, "/session/authenticator/confirmation", s.admin, codeBody(m.h.code(secret))); res.status != http.StatusNoContent {
		t.Fatalf("confirm enrolment: %d %s", res.status, res.body)
	}
	if res := m.departments(http.MethodPost, s.admin, "", `{"name":"Obras"}`); res.status != http.StatusCreated {
		t.Fatalf("admin power after enrolment: %d %s", res.status, res.body)
	}
}

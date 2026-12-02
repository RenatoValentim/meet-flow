package main

import (
	"net/http"
	"testing"
	"time"
)

func (m *member) setStatus(session, membership, status string) apiResponse {
	return m.h.request(http.MethodPut, organizationURL+m.organization+"/memberships/"+membership+"/status", session,
		`{"status":"`+status+`"}`)
}

func (m *member) profileStatus(session string) int {
	return m.h.request(http.MethodGet, organizationURL+m.organization+"/profile", session, "").status
}

func TestAcceptanceASuspendedMembershipLosesAccessAndKeepsItsDepartments(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m

	if res := m.setStatus(s.admin, s.collaborator.membership, "suspended"); res.status != http.StatusOK {
		t.Fatalf("suspend: %d %s", res.status, res.body)
	}
	if status := m.profileStatus(s.collaborator.session); status != http.StatusUnauthorized {
		t.Fatalf("suspended session still works: %d", status)
	}
	if res := m.setStatus(s.admin, s.collaborator.membership, "active"); res.status != http.StatusOK {
		t.Fatalf("reactivate: %d %s", res.status, res.body)
	}
	if roles := m.peopleRoles(t, s.admin, s.health); roles["colaborador@exemplo.example"] != "collaborator" {
		t.Fatalf("the reactivated Membership lost its Department: %v", roles)
	}
	if status := m.profileStatus(s.collaborator.session); status != http.StatusOK {
		t.Fatalf("reactivated session: %d", status)
	}
	if m.adminAuditCount(t, "membership_suspended") != 1 || m.adminAuditCount(t, "membership_reactivated") != 1 {
		t.Fatal("suspension and reactivation must leave Audit Records")
	}
}

func TestAcceptanceAnEndedMembershipIsPermanent(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m

	if res := m.setStatus(s.admin, s.collaborator.membership, "ended"); res.status != http.StatusOK {
		t.Fatalf("end: %d %s", res.status, res.body)
	}
	for _, status := range []string{"active", "suspended"} {
		if res := m.setStatus(s.admin, s.collaborator.membership, status); res.status != http.StatusConflict ||
			res.errorCode(t) != "membership_ended" {
			t.Errorf("%s after end: %d %s", status, res.status, res.body)
		}
	}
	if m.adminAuditCount(t, "membership_ended") != 1 {
		t.Fatal("ending must leave an Audit Record")
	}
}

func TestAcceptanceAnEndDateEndsTheMembershipWhenReached(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m
	endsAt := m.h.clock.Now().Add(time.Hour).Format(time.RFC3339)

	res := m.h.request(http.MethodPut, organizationURL+m.organization+"/memberships/"+s.collaborator.membership+"/end-date",
		s.admin, `{"ends_at":"`+endsAt+`"}`)
	if res.status != http.StatusOK {
		t.Fatalf("set end date: %d %s", res.status, res.body)
	}
	if status := m.profileStatus(s.collaborator.session); status != http.StatusOK {
		t.Fatalf("before the end date: %d", status)
	}
	m.h.clock.advance(time.Hour)
	if status := m.profileStatus(s.collaborator.session); status != http.StatusUnauthorized {
		t.Fatalf("at the end date: %d", status)
	}
	if res := m.setStatus(s.admin, s.collaborator.membership, "active"); res.status != http.StatusConflict {
		t.Fatalf("an end date must end the Membership for good: %d %s", res.status, res.body)
	}
}

func TestAcceptanceOnlyAnAdminChangesMembershipsOfTheirOrganization(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m
	second := m.joinAnotherOrganization(t, "Secretaria de Saúde")

	if res := m.setStatus(s.manager.session, s.collaborator.membership, "suspended"); res.status != http.StatusForbidden {
		t.Errorf("a manager suspended someone: %d %s", res.status, res.body)
	}
	if res := m.setStatus(s.admin, m.membershipIn(t, second), "suspended"); res.status != http.StatusNotFound {
		t.Errorf("a Membership of another Organization was reached: %d %s", res.status, res.body)
	}
	if res := m.setStatus(s.admin, m.ownMembership(t), "bogus"); res.status != http.StatusBadRequest {
		t.Errorf("an unknown status was accepted: %d %s", res.status, res.body)
	}
}

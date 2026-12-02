package main

import (
	"encoding/json"
	"net/http"
	"testing"
)

func (m *member) setDepartmentStatus(session, department, status string) apiResponse {
	return m.h.request(http.MethodPut, organizationURL+m.organization+departmentsPath+"/"+department+"/status", session,
		`{"status":"`+status+`"}`)
}

func departmentStatuses(t *testing.T, res apiResponse) map[string]string {
	t.Helper()
	var view struct {
		Departments []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"departments"`
	}
	if res.status != http.StatusOK || json.Unmarshal(res.body, &view) != nil {
		t.Fatalf("list departments: %d %s", res.status, res.body)
	}
	statuses := map[string]string{}
	for _, d := range view.Departments {
		statuses[d.Name] = d.Status
	}
	return statuses
}

func TestAcceptanceAnInactiveDepartmentLosesItsPeopleAndIsNotOfferedForWork(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m
	pending := m.inviteTo(s.admin, s.health, "nova@exemplo.example", "collaborator")
	token := tokenFromLink(m.h.mail.lastInvitation().Link)

	if res := m.setDepartmentStatus(s.manager.session, s.health, "inactive"); res.status != http.StatusForbidden {
		t.Fatalf("a manager inactivated a Department: %d %s", res.status, res.body)
	}
	if res := m.setDepartmentStatus(s.admin, s.health, "inactive"); res.status != http.StatusOK {
		t.Fatalf("inactivate: %d %s", res.status, res.body)
	}

	if roles := m.peopleRoles(t, s.admin, s.health); len(roles) != 0 {
		t.Fatalf("people kept in an Inactive Department: %v", roles)
	}
	if roles := m.peopleRoles(t, s.admin, s.educ); len(roles) != 1 {
		t.Fatalf("another Department lost its people: %v", roles)
	}
	if statuses := departmentStatuses(t, m.departments(http.MethodGet, s.admin, "", "")); statuses["Saúde"] != "inactive" {
		t.Fatalf("statuses %v", statuses)
	}
	if res := m.inviteTo(s.admin, s.health, "outra@exemplo.example", "collaborator"); res.status != http.StatusNotFound {
		t.Fatalf("invited to an Inactive Department: %d %s", res.status, res.body)
	}
	if res := m.assign(s.admin, s.health, s.outsider.membership, "collaborator"); res.status != http.StatusNotFound {
		t.Fatalf("placed in an Inactive Department: %d %s", res.status, res.body)
	}
	if res := m.h.request(http.MethodGet, "/invitations/"+token, "", ""); res.status < http.StatusBadRequest || pending.status != http.StatusCreated {
		t.Fatalf("a pending Invitation to the Department survived: %d", res.status)
	}
	if res := m.setDepartmentStatus(s.admin, s.health, "inactive"); res.status != http.StatusConflict {
		t.Fatalf("inactivate twice: %d %s", res.status, res.body)
	}
	if m.adminAuditCount(t, "department_inactivated") != 1 {
		t.Fatal("inactivation left no Audit Record")
	}
}

func TestAcceptanceAReactivatedDepartmentStartsEmptyAndNamesStayUniqueAmongActiveOnes(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m
	m.setDepartmentStatus(s.admin, s.health, "inactive")

	if res := m.departments(http.MethodPost, s.admin, "", departmentHealth); res.status != http.StatusCreated {
		t.Fatalf("reuse the name of an Inactive Department: %d %s", res.status, res.body)
	}
	if res := m.setDepartmentStatus(s.admin, s.health, "active"); res.status != http.StatusConflict ||
		res.errorCode(t) != "department_name_taken" {
		t.Fatalf("reactivate under a taken name: %d %s", res.status, res.body)
	}
	m.departments(http.MethodPut, s.admin, s.health, `{"name":"Saúde Antiga"}`)
	if res := m.setDepartmentStatus(s.admin, s.health, "active"); res.status != http.StatusOK {
		t.Fatalf("reactivate: %d %s", res.status, res.body)
	}
	if roles := m.peopleRoles(t, s.admin, s.health); len(roles) != 0 {
		t.Fatalf("a reactivated Department has people: %v", roles)
	}
	if m.adminAuditCount(t, "department_reactivated") != 1 {
		t.Fatal("reactivation left no Audit Record")
	}
}

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

const (
	accessDenied = "access_denied"
	departmentEd = `{"name":"Educação"}`
)

type departmentSetting struct {
	m                      *member
	admin, health, educ    string
	manager, collaborator  person
	otherManager, outsider person
}

func newDepartmentSetting(t *testing.T) departmentSetting {
	t.Helper()
	m := newMember(t)
	admin := m.logIn(t).field(t, "session_token")
	health := m.departments(http.MethodPost, admin, "", departmentHealth).field(t, "id")
	educ := m.departments(http.MethodPost, admin, "", departmentEd).field(t, "id")
	return departmentSetting{
		m: m, admin: admin, health: health, educ: educ,
		manager:      m.personIn(t, "gestora@exemplo.example", health, "department_manager"),
		collaborator: m.personIn(t, "colaborador@exemplo.example", health, "collaborator"),
		otherManager: m.personIn(t, "gestor@exemplo.example", health, "department_manager"),
		outsider:     m.personIn(t, "educacao@exemplo.example", educ, "collaborator"),
	}
}

func TestAcceptanceADepartmentManagerStaffsOnlyTheirOwnDepartment(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m

	cases := map[string]struct {
		res  apiResponse
		want int
	}{
		"invite a collaborator":    {m.inviteTo(s.manager.session, s.health, "nova@exemplo.example", "collaborator"), http.StatusCreated},
		"invite a reader":          {m.inviteTo(s.manager.session, s.health, "leitora@exemplo.example", "department_reader"), http.StatusCreated},
		"invite a manager":         {m.inviteTo(s.manager.session, s.health, "chefe@exemplo.example", "department_manager"), http.StatusForbidden},
		"invite elsewhere":         {m.inviteTo(s.manager.session, s.educ, "outra@exemplo.example", "collaborator"), http.StatusForbidden},
		"remove another manager":   {m.unassign(s.manager.session, s.health, s.otherManager.membership), http.StatusForbidden},
		"remove elsewhere":         {m.unassign(s.manager.session, s.educ, s.outsider.membership), http.StatusForbidden},
		"change a role":            {m.assign(s.manager.session, s.health, s.collaborator.membership, "department_reader"), http.StatusForbidden},
		"collaborator invites":     {m.inviteTo(s.collaborator.session, s.health, "x@exemplo.example", "collaborator"), http.StatusForbidden},
		"collaborator lists":       {m.h.request(http.MethodGet, m.peoplePath(s.health), s.collaborator.session, ""), http.StatusForbidden},
		"remove a collaborator":    {m.unassign(s.manager.session, s.health, s.collaborator.membership), http.StatusNoContent},
		"remove a removed one":     {m.unassign(s.manager.session, s.health, s.collaborator.membership), http.StatusNotFound},
		"manager edits department": {m.departments(http.MethodPut, s.manager.session, s.health, `{"name":"X"}`), http.StatusForbidden},
	}
	for name, c := range cases {
		if c.res.status != c.want {
			t.Errorf("%s: %d %s", name, c.res.status, c.res.body)
		}
	}
	if got := m.peopleRoles(t, s.manager.session, s.health); len(got) != 2 {
		t.Fatalf("people of health after removal: %v", got)
	}
}

func TestAcceptanceAnAdminPlacesPeopleWithADifferentRoleInEachDepartment(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m

	if res := m.assign(s.admin, s.educ, s.manager.membership, "department_reader"); res.status != http.StatusOK {
		t.Fatalf("assign to education: %d %s", res.status, res.body)
	}
	if res := m.assign(s.admin, s.health, s.otherManager.membership, "collaborator"); res.status != http.StatusOK {
		t.Fatalf("demote manager: %d %s", res.status, res.body)
	}
	if res := m.unassign(s.admin, s.health, s.manager.membership); res.status != http.StatusNoContent {
		t.Fatalf("remove manager: %d %s", res.status, res.body)
	}

	health, educ := m.peopleRoles(t, s.admin, s.health), m.peopleRoles(t, s.admin, s.educ)
	if health["gestor@exemplo.example"] != "collaborator" || health["gestora@exemplo.example"] != "" ||
		educ["gestora@exemplo.example"] != "department_reader" {
		t.Fatalf("health %v, education %v", health, educ)
	}
	if res := m.inviteTo(s.admin, s.health, "chefe@exemplo.example", "department_manager"); res.status != http.StatusCreated {
		t.Fatalf("an admin staffs a Department without a manager: %d %s", res.status, res.body)
	}
	if m.adminAuditCount(t, "department_assignment_changed") != 2 || m.adminAuditCount(t, "department_assignment_removed") != 1 {
		t.Fatal("assignment changes must leave Audit Records")
	}
}

func TestAcceptanceAnAdminWhoJoinsADepartmentIsVisibleToItsManagers(t *testing.T) {
	s := newDepartmentSetting(t)
	m := s.m

	if res := m.assign(s.admin, s.health, m.ownMembership(t), "department_reader"); res.status != http.StatusOK {
		t.Fatalf("self assignment: %d %s", res.status, res.body)
	}

	notices := m.h.mail.assignmentNotices()
	if len(notices) != 2 || notices[0].Department != "Saúde" {
		t.Fatalf("notices %+v, want one per Department Manager of Saúde", notices)
	}
	if m.adminAuditCount(t, "department_assignment_changed") != 1 {
		t.Fatal("the self assignment left no Audit Record")
	}
}

func TestAcceptanceACollaboratorSeesTheirProfileAndDepartments(t *testing.T) {
	s := newDepartmentSetting(t)

	res := s.m.h.request(http.MethodGet, organizationURL+s.m.organization+"/profile", s.collaborator.session, "")

	var profile struct {
		Name        string `json:"name"`
		Departments []struct {
			Name string `json:"name"`
			Role string `json:"role"`
		} `json:"departments"`
	}
	if res.status != http.StatusOK || json.Unmarshal(res.body, &profile) != nil || len(profile.Departments) != 1 ||
		profile.Departments[0].Name != "Saúde" || profile.Departments[0].Role != "collaborator" {
		t.Fatalf("profile: %d %s", res.status, res.body)
	}
}

func (m *member) peoplePath(department string) string {
	return organizationURL + m.organization + departmentsPath + "/" + department + "/assignments"
}

func (m *member) peopleRoles(t *testing.T, session, department string) map[string]string {
	t.Helper()
	res := m.h.request(http.MethodGet, m.peoplePath(department), session, "")
	var view struct {
		People []struct {
			Name string `json:"name"`
			Role string `json:"role"`
		} `json:"people"`
	}
	if res.status != http.StatusOK || json.Unmarshal(res.body, &view) != nil {
		t.Fatalf("list people: %d %s", res.status, res.body)
	}
	roles := map[string]string{}
	for _, p := range view.People {
		roles[p.Name] = p.Role
	}
	return roles
}

func (m *member) ownMembership(t *testing.T) string {
	t.Helper()
	var id string
	if err := m.h.pool.QueryRow(context.Background(), `SELECT ms.id::text FROM memberships ms JOIN users u ON u.id = ms.user_id
		WHERE u.email = $1 AND ms.organization_id = $2`, memberEmail, m.organization).Scan(&id); err != nil {
		t.Fatalf("own membership: %v", err)
	}
	return id
}

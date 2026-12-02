package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"
)

const (
	departmentsPath  = "/departments"
	adminRequired    = "organization_admin_required"
	departmentHealth = `{"name":"Saúde","code":"SMS"}`
)

func TestAcceptanceAnOrganizationAdminChangesNameAndTimeZone(t *testing.T) {
	m := newMember(t)
	session := m.logIn(t).field(t, "session_token")

	res := m.h.request(http.MethodPut, organizationURL+m.organization, session,
		`{"name":"Prefeitura Municipal de Exemplo","time_zone":"America/Manaus"}`)

	if res.status != http.StatusOK || res.field(t, "name") != "Prefeitura Municipal de Exemplo" {
		t.Fatalf("change settings: %d %s", res.status, res.body)
	}
	read := m.read(session, m.organization)
	if read.field(t, "name") != "Prefeitura Municipal de Exemplo" || read.field(t, "time_zone") != "America/Manaus" {
		t.Fatalf("read after change: %s", read.body)
	}
	if got := m.adminAuditCount(t, "organization_settings_changed"); got != 1 {
		t.Fatalf("%d settings Audit Records, want 1", got)
	}
}

func TestAcceptanceAnOrganizationAdminCreatesEditsAndListsDepartments(t *testing.T) {
	m := newMember(t)
	session := m.logIn(t).field(t, "session_token")

	health := m.departments(http.MethodPost, session, "", departmentHealth)
	if health.status != http.StatusCreated || health.field(t, "code") != "SMS" {
		t.Fatalf("create health: %d %s", health.status, health.body)
	}
	if res := m.departments(http.MethodPost, session, "", `{"name":"Educação"}`); res.status != http.StatusCreated || containsField(res.body, "code") {
		t.Fatalf("create education without a code: %d %s", res.status, res.body)
	}
	edited := m.departments(http.MethodPut, session, health.field(t, "id"), `{"name":"Atenção Primária"}`)
	if edited.status != http.StatusOK || edited.field(t, "name") != "Atenção Primária" || containsField(edited.body, "code") {
		t.Fatalf("edit: %d %s", edited.status, edited.body)
	}

	listed := m.departments(http.MethodGet, session, "", "")
	if got, want := departmentNames(t, listed), []string{"Atenção Primária", "Educação"}; !slices.Equal(got, want) {
		t.Fatalf("listed %v, want %v in name order", got, want)
	}
	if m.adminAuditCount(t, "department_created") != 2 || m.adminAuditCount(t, "department_changed") != 1 {
		t.Fatal("each Department change must leave one Audit Record by the admin")
	}
}

func TestAcceptanceDepartmentNamesAreUniqueInAnOrganization(t *testing.T) {
	m := newMember(t)
	session := m.logIn(t).field(t, "session_token")
	m.departments(http.MethodPost, session, "", departmentHealth)
	education := m.departments(http.MethodPost, session, "", `{"name":"Educação"}`)

	duplicate := m.departments(http.MethodPost, session, "", `{"name":" saúde "}`)
	renamed := m.departments(http.MethodPut, session, education.field(t, "id"), `{"name":"SAÚDE"}`)

	for name, res := range map[string]apiResponse{"create": duplicate, "rename": renamed} {
		if res.status != http.StatusConflict || res.errorCode(t) != "department_name_taken" {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if got := departmentNames(t, m.departments(http.MethodGet, session, "", "")); len(got) != 2 {
		t.Fatalf("departments %v", got)
	}
}

func TestAcceptanceOnlyAnOrganizationAdminManagesSettingsAndDepartments(t *testing.T) {
	m := newMember(t)
	admin := m.logIn(t).field(t, "session_token")
	health := m.departments(http.MethodPost, admin, "", departmentHealth).field(t, "id")
	colleague := m.colleagueSession(t)

	attempts := map[string]apiResponse{
		"settings": m.h.request(http.MethodPut, organizationURL+m.organization, colleague, `{"name":"X","time_zone":"UTC"}`),
		"create":   m.departments(http.MethodPost, colleague, "", `{"name":"X"}`),
		"edit":     m.departments(http.MethodPut, colleague, health, `{"name":"X"}`),
		"list":     m.departments(http.MethodGet, colleague, "", ""),
	}

	for name, res := range attempts {
		if res.status != http.StatusForbidden || res.errorCode(t) != adminRequired {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if read := m.read(admin, m.organization); read.field(t, "name") != "Prefeitura de Exemplo" {
		t.Fatalf("a refused change was applied: %s", read.body)
	}
}

func TestAcceptanceAnotherOrganizationCannotReachTheseDepartments(t *testing.T) {
	m := newMember(t)
	session := m.logIn(t).field(t, "session_token")
	other := m.otherOrganization(t)
	foreign := m.foreignDepartment(t, other)

	attempts := map[string]apiResponse{
		"settings": m.h.request(http.MethodPut, organizationURL+other, session, `{"name":"X","time_zone":"UTC"}`),
		"list":     m.h.request(http.MethodGet, organizationURL+other+departmentsPath, session, ""),
		"create":   m.h.request(http.MethodPost, organizationURL+other+departmentsPath, session, `{"name":"X"}`),
	}
	for name, res := range attempts {
		if res.status != http.StatusNotFound || res.errorCode(t) != "organization_not_found" {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	foreignEdit := m.departments(http.MethodPut, session, foreign, `{"name":"X"}`)
	missingEdit := m.departments(http.MethodPut, session, uuid.NewString(), `{"name":"X"}`)
	if foreignEdit.status != http.StatusNotFound || string(foreignEdit.body) != string(missingEdit.body) {
		t.Errorf("edit foreign %d %s, missing %d %s", foreignEdit.status, foreignEdit.body, missingEdit.status, missingEdit.body)
	}
	if got := departmentNames(t, m.departments(http.MethodGet, session, "", "")); len(got) != 0 {
		t.Fatalf("another Organization's Departments are listed: %v", got)
	}
}

func (m *member) departments(method, session, department, body string) apiResponse {
	path := organizationURL + m.organization + departmentsPath
	if department != "" {
		path += "/" + department
	}
	return m.h.request(method, path, session, body)
}

func departmentNames(t *testing.T, res apiResponse) []string {
	t.Helper()
	var view struct {
		Departments []struct {
			Name string `json:"name"`
		} `json:"departments"`
	}
	if res.status != http.StatusOK || json.Unmarshal(res.body, &view) != nil {
		t.Fatalf("list departments: %d %s", res.status, res.body)
	}
	names := make([]string, 0, len(view.Departments))
	for _, department := range view.Departments {
		names = append(names, department.Name)
	}
	return names
}

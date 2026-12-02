package main

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	inviteeEmail    = "pessoa@exemplo.example"
	invitationsPath = "/invitations"
)

func TestAcceptanceAnInvitedPersonJoinsADepartmentWithItsRole(t *testing.T) {
	m := newMember(t)
	admin := m.logIn(t).field(t, "session_token")
	health := m.departments(http.MethodPost, admin, "", departmentHealth).field(t, "id")

	if res := m.inviteMember(admin, health, "collaborator"); res.status != http.StatusCreated {
		t.Fatalf("invite: %d %s", res.status, res.body)
	}
	token := tokenFromLink(m.h.mail.lastInvitation().Link)
	view := m.h.request(http.MethodGet, "/invitations/"+token, "", "")
	if view.field(t, "role") != "collaborator" || view.field(t, "department_name") != "Saúde" ||
		view.field(t, "organization_name") != "Prefeitura de Exemplo" {
		t.Fatalf("view: %s", view.body)
	}
	o := &onboarding{h: m.h, organization: m.organization}
	proof := o.confirmEmail(t, token)
	secret := o.setUpAccount(t, token, proof)
	if res := m.h.request(http.MethodPost, "/invitations/"+token+"/acceptance", proof, codeBody(m.h.code(secret))); res.status != http.StatusCreated {
		t.Fatalf("accept: %d %s", res.status, res.body)
	}

	if role := m.assignmentRole(t, health); role != "collaborator" {
		t.Fatalf("department role %q, want collaborator", role)
	}
	invitee := &member{h: m.h, organization: m.organization, secret: secret}
	if got := invitee.logInAs(t, inviteeEmail).field(t, activeOrgField); got != m.organization {
		t.Fatalf("the invited person starts in %q", got)
	}
	if m.adminAuditCount(t, "member_invited") != 1 {
		t.Fatal("the Invitation left no Audit Record by the admin")
	}
}

func TestAcceptanceARevokedInvitationGrantsNothing(t *testing.T) {
	m := newMember(t)
	admin := m.logIn(t).field(t, "session_token")
	health := m.departments(http.MethodPost, admin, "", departmentHealth).field(t, "id")
	invitation := m.inviteMember(admin, health, "department_reader").field(t, "invitation_id")
	token := tokenFromLink(m.h.mail.lastInvitation().Link)

	if res := m.revokeInvitation(admin, invitation); res.status != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", res.status, res.body)
	}

	if res := m.h.request(http.MethodGet, "/invitations/"+token, "", ""); res.status < http.StatusBadRequest {
		t.Fatalf("a revoked Invitation is still viewable: %d %s", res.status, res.body)
	}
	if res := m.revokeInvitation(admin, invitation); res.status != http.StatusNotFound || res.errorCode(t) != "invitation_not_found" {
		t.Fatalf("revoke twice: %d %s", res.status, res.body)
	}
	if m.adminAuditCount(t, "invitation_revoked") != 1 {
		t.Fatal("the revocation left no Audit Record by the admin")
	}
}

func TestAcceptanceOnlyAnOrganizationAdminInvitesToItsOwnDepartments(t *testing.T) {
	m := newMember(t)
	admin := m.logIn(t).field(t, "session_token")
	health := m.departments(http.MethodPost, admin, "", departmentHealth).field(t, "id")
	invitation := m.inviteMember(admin, health, "collaborator").field(t, "invitation_id")
	colleague := m.colleagueSession(t)
	foreign := m.foreignDepartment(t, m.otherOrganization(t))

	cases := map[string]struct {
		res    apiResponse
		status int
		code   string
	}{
		"colleague invites":     {m.inviteMember(colleague, health, "collaborator"), http.StatusForbidden, adminRequired},
		"colleague revokes":     {m.revokeInvitation(colleague, invitation), http.StatusForbidden, adminRequired},
		"foreign department":    {m.inviteMember(admin, foreign, "collaborator"), http.StatusNotFound, "department_not_found"},
		"missing department":    {m.inviteMember(admin, uuid.NewString(), "collaborator"), http.StatusNotFound, "department_not_found"},
		"organization role":     {m.inviteMember(admin, health, "organization_admin"), http.StatusBadRequest, "invalid_department_role"},
		"foreign invitation id": {m.revokeInvitation(admin, uuid.NewString()), http.StatusNotFound, "invitation_not_found"},
	}
	for name, c := range cases {
		if c.res.status != c.status || c.res.errorCode(t) != c.code {
			t.Errorf("%s: %d %s", name, c.res.status, c.res.body)
		}
	}
}

func (m *member) inviteMember(session, department, role string) apiResponse {
	return m.h.request(http.MethodPost, organizationURL+m.organization+invitationsPath, session,
		`{"email":"`+inviteeEmail+`","department_id":"`+department+`","role":"`+role+`"}`)
}

func (m *member) revokeInvitation(session, invitation string) apiResponse {
	return m.h.request(http.MethodDelete, organizationURL+m.organization+invitationsPath+"/"+invitation, session, "")
}

func (m *member) assignmentRole(t *testing.T, department string) string {
	t.Helper()
	var role string
	err := m.h.pool.QueryRow(context.Background(), `SELECT a.role FROM department_assignments a
		JOIN memberships ms ON ms.id = a.membership_id JOIN users u ON u.id = ms.user_id
		WHERE a.department_id = $1 AND u.email = $2 AND ms.organization_role IS NULL AND ms.job_title = 'Secretary'`,
		department, inviteeEmail).Scan(&role)
	if err != nil {
		t.Fatalf("read assignment: %v", err)
	}
	return role
}

func TestAcceptanceAnInvitedPersonChoosesEmailCodesAsSecondFactor(t *testing.T) {
	m := newMember(t)
	admin := m.logIn(t).field(t, "session_token")
	health := m.departments(http.MethodPost, admin, "", departmentHealth).field(t, "id")
	m.inviteMember(admin, health, "collaborator")
	token := tokenFromLink(m.h.mail.lastInvitation().Link)
	o := &onboarding{h: m.h, organization: m.organization}
	proof := o.confirmEmail(t, token)
	body := `{"name":"Ana Souza","job_title":"Secretary","password":"` + strongPassword + `","second_factor":"email_code"}`
	if res := m.h.request(http.MethodPost, "/invitations/"+token+"/account", proof, body); res.status != http.StatusOK ||
		res.field(t, "second_factor") != "email_code" || containsField(res.body, "authenticator_uri") {
		t.Fatalf("set up account: %d %s", res.status, res.body)
	}
	if res := m.h.request(http.MethodPost, "/invitations/"+token+"/acceptance", proof, `{"code":""}`); res.status != http.StatusCreated {
		t.Fatalf("accept: %d %s", res.status, res.body)
	}

	begin := m.h.request(http.MethodPost, "/login", "", credentialsBody(t, inviteeEmail, strongPassword))
	if begin.status != http.StatusOK || begin.field(t, "second_factor") != "email_code" {
		t.Fatalf("login: %d %s", begin.status, begin.body)
	}
	attempt, sent := begin.field(t, "login_attempt_token"), m.h.mail.lastLoginCode()
	if sent.To != inviteeEmail || sent.ValidFor != 10*time.Minute {
		t.Fatalf("login code mail %+v", sent)
	}
	if res := m.h.request(http.MethodPost, "/login/second-factor", attempt, codeBody("000000")); res.status != http.StatusUnauthorized {
		t.Fatalf("wrong code: %d %s", res.status, res.body)
	}
	done := m.h.request(http.MethodPost, "/login/second-factor", attempt, codeBody(sent.Code))
	if done.status != http.StatusCreated || done.field(t, activeOrgField) != m.organization {
		t.Fatalf("second factor: %d %s", done.status, done.body)
	}
	if res := m.h.request(http.MethodPost, "/login/second-factor", attempt, codeBody(sent.Code)); res.status != http.StatusUnauthorized {
		t.Fatalf("reused code: %d %s", res.status, res.body)
	}
}

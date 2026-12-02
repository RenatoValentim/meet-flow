package main

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
)

const secondOrganizationName = "Secretaria de Educação"

func TestAcceptanceAPersonWithALoginJoinsAnotherOrganizationWithIt(t *testing.T) {
	m := newMember(t)
	second := m.h.request(http.MethodPost, "/organizations", m.platform,
		`{"name":"`+secondOrganizationName+`","time_zone":"America/Sao_Paulo","contact_email":"contato@educacao.example"}`).field(t, "id")
	if res := m.h.request(http.MethodPost, organizationURL+second+"/first-admin-invitation", m.platform,
		`{"email":"`+memberEmail+`"}`); res.status != http.StatusCreated {
		t.Fatalf("invite: %d %s", res.status, res.body)
	}
	token := tokenFromLink(m.h.mail.lastInvitation().Link)
	o := &onboarding{h: m.h, organization: second}
	proof, hasLogin := o.confirmEmailOf(t, token)
	if !hasLogin {
		t.Fatal("the confirmed person was not told to use their login")
	}
	if res := m.h.request(http.MethodPost, "/invitations/"+token+"/account", proof, accountBody); res.status != http.StatusConflict {
		t.Fatalf("a second account was set up: %d %s", res.status, res.body)
	}
	wrong := m.acceptWithLogin(token, proof, "not the passphrase 1", m.h.code(m.secret))
	if wrong.status != http.StatusUnauthorized || wrong.errorCode(t) != "existing_login_refused" {
		t.Fatalf("wrong password: %d %s", wrong.status, wrong.body)
	}

	m.h.clock.advance(totpStep)
	if res := m.acceptWithLogin(token, proof, strongPassword, m.h.code(m.secret)); res.status != http.StatusCreated {
		t.Fatalf("accept with login: %d %s", res.status, res.body)
	}

	session := m.logIn(t).field(t, "session_token")
	got := sessionOrganizations(t, m.h.request(http.MethodGet, "/session", session, ""))
	want := []organizationChoice{{m.organization, "Prefeitura de Exemplo"}, {second, secondOrganizationName}}
	if !slices.Equal(got, want) {
		t.Fatalf("organizations %v, want %v", got, want)
	}
	if titles := m.jobTitles(t); !slices.Equal(titles, []string{"Diretora", "Secretary"}) {
		t.Fatalf("job titles %v, want one per Membership", titles)
	}
}

func TestAcceptanceAnInviterCannotTellWhetherAnEmailHasALogin(t *testing.T) {
	m := newMember(t)
	admin := m.logIn(t).field(t, "session_token")
	health := m.departments(http.MethodPost, admin, "", departmentHealth).field(t, "id")
	m.h.sessionOfUser("ordinary@customer.example", false)

	existing := m.h.request(http.MethodPost, organizationURL+m.organization+invitationsPath, admin,
		`{"email":"ordinary@customer.example","department_id":"`+health+`","role":"collaborator"}`)
	fresh := m.inviteMember(admin, health, "collaborator")

	if existing.status != fresh.status || containsField(existing.body, "invitation_id") != containsField(fresh.body, "invitation_id") ||
		len(existing.body) != len(fresh.body) {
		t.Fatalf("existing %d %s, new %d %s", existing.status, existing.body, fresh.status, fresh.body)
	}
}

func (o *onboarding) confirmEmailOf(t *testing.T, token string) (string, bool) {
	t.Helper()
	if res := o.h.request(http.MethodPost, "/invitations/"+token+"/email-code", "", ""); res.status != http.StatusNoContent {
		t.Fatalf("send code: %d %s", res.status, res.body)
	}
	res := o.h.request(http.MethodPost, "/invitations/"+token+"/email-code/confirmation", "", codeBody(o.h.mail.lastCode().Code))
	if res.status != http.StatusOK {
		t.Fatalf("confirm code: %d %s", res.status, res.body)
	}
	return res.field(t, "proof_token"), containsTrue(res.body, "has_login")
}

func (m *member) acceptWithLogin(token, proof, password, code string) apiResponse {
	return m.h.request(http.MethodPost, "/invitations/"+token+"/membership", proof,
		`{"name":"Ana S.","job_title":"Diretora","password":"`+password+`","code":"`+code+`"}`)
}

func (m *member) jobTitles(t *testing.T) []string {
	t.Helper()
	rows, err := m.h.pool.Query(context.Background(), `SELECT ms.job_title FROM memberships ms
		JOIN users u ON u.id = ms.user_id WHERE u.email = $1 ORDER BY ms.job_title`, memberEmail)
	if err != nil {
		t.Fatalf("read memberships: %v", err)
	}
	var titles []string
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			t.Fatalf("scan: %v", err)
		}
		titles = append(titles, title)
	}
	return titles
}

func containsTrue(body []byte, name string) bool {
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(body, &fields)
	return string(fields[name]) == "true"
}

func TestAcceptanceAnInvitationCannotDuplicateAMembership(t *testing.T) {
	m := newMember(t)
	admin := m.logIn(t).field(t, "session_token")
	health := m.departments(http.MethodPost, admin, "", departmentHealth).field(t, "id")
	m.h.request(http.MethodPost, organizationURL+m.organization+invitationsPath, admin,
		`{"email":"`+memberEmail+`","department_id":"`+health+`","role":"collaborator"}`)
	token := tokenFromLink(m.h.mail.lastInvitation().Link)
	proof, _ := (&onboarding{h: m.h}).confirmEmailOf(t, token)

	m.h.clock.advance(totpStep)
	res := m.acceptWithLogin(token, proof, strongPassword, m.h.code(m.secret))

	if res.status != http.StatusConflict || res.errorCode(t) != "already_member" {
		t.Fatalf("accept: %d %s", res.status, res.body)
	}
}

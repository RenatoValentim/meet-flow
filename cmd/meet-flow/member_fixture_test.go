package main

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

type member struct {
	h              *harness
	organization   string
	secret         []byte
	platform       string
	platformSecret []byte
}

func newMember(t *testing.T) *member {
	t.Helper()
	o := newOnboarding(t)
	token := o.invitedToken(t)
	proof := o.confirmEmail(t, token)
	secret := o.setUpAccount(t, token, proof)
	if res := o.h.request(http.MethodPost, "/invitations/"+token+"/acceptance", proof, codeBody(o.h.code(secret))); res.status != http.StatusCreated {
		t.Fatalf("accept: %d %s", res.status, res.body)
	}
	return &member{h: o.h, organization: o.organization, secret: secret, platform: o.session, platformSecret: o.adminSecret}
}

func (m *member) logIn(t *testing.T) apiResponse {
	t.Helper()
	return m.logInAs(t, memberEmail)
}

func (m *member) logInAs(t *testing.T, email string) apiResponse {
	t.Helper()
	m.h.clock.advance(totpStep)
	begin := m.h.request(http.MethodPost, "/login", "", credentialsBody(t, email, strongPassword))
	if begin.status != http.StatusOK {
		t.Fatalf("login: %d %s", begin.status, begin.body)
	}
	res := m.h.request(http.MethodPost, "/login/second-factor", begin.field(t, "login_attempt_token"),
		codeBody(m.h.code(m.secret)))
	if res.status != http.StatusCreated {
		t.Fatalf("second factor: %d %s", res.status, res.body)
	}
	return res
}

func (m *member) joinAnotherOrganization(t *testing.T, name string) string {
	t.Helper()
	ctx := context.Background()
	id := uuid.NewString()
	_, err := m.h.pool.Exec(ctx, `INSERT INTO organizations (id, name, time_zone, contact_email, status, created_at)
		VALUES ($1, $2, 'America/Sao_Paulo', 'contato@outra.example', 'active', $3)`, id, name, m.h.clock.Now())
	if err != nil {
		t.Fatalf("insert organization: %v", err)
	}
	_, err = m.h.pool.Exec(ctx, `INSERT INTO memberships (id, user_id, organization_id, name, job_title, status, created_at)
		SELECT $1, id, $2, 'Ana Souza', 'Advisor', 'active', $3 FROM users WHERE email = $4`,
		uuid.NewString(), id, m.h.clock.Now(), memberEmail)
	if err != nil {
		t.Fatalf("insert membership: %v", err)
	}
	return id
}

func (m *member) otherOrganization(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	_, err := m.h.pool.Exec(context.Background(), `INSERT INTO organizations
		(id, name, time_zone, contact_email, status, created_at)
		VALUES ($1, 'Câmara Vizinha', 'UTC', 'contato@vizinha.example', 'active', $2)`, id, m.h.clock.Now())
	if err != nil {
		t.Fatalf("insert organization: %v", err)
	}
	return id
}

func (m *member) choose(session, organization string) apiResponse {
	return m.h.request(http.MethodPut, chooseOrgPath, session, `{"organization_id":"`+organization+`"}`)
}

func (m *member) read(session, organization string) apiResponse {
	return m.h.request(http.MethodGet, organizationURL+organization, session, "")
}

type organizationChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func sessionOrganizations(t *testing.T, res apiResponse) []organizationChoice {
	t.Helper()
	var view struct {
		Organizations []organizationChoice `json:"organizations"`
	}
	if err := json.Unmarshal(res.body, &view); err != nil {
		t.Fatalf("decode session %q: %v", res.body, err)
	}
	return view.Organizations
}

func (m *member) suspendIn(t *testing.T, organization string) {
	t.Helper()
	if _, err := m.h.pool.Exec(context.Background(), `UPDATE memberships SET status = 'suspended'
		WHERE organization_id = $1`, organization); err != nil {
		t.Fatalf("suspend: %v", err)
	}
}

func containsField(body []byte, name string) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil {
		return false
	}
	_, found := fields[name]
	return found
}

package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

type person struct {
	session    string
	membership string
}

func (m *member) personIn(t *testing.T, email, department, role string) person {
	t.Helper()
	ctx := context.Background()
	user, membership, now := uuid.NewString(), uuid.NewString(), m.h.clock.Now()
	_, err := m.h.pool.Exec(ctx, `INSERT INTO users (id, email, password_hash, sealed_second_factor_secret)
		VALUES ($1, $2, 'hash', 'sealed')`, user, email)
	if err == nil {
		_, err = m.h.pool.Exec(ctx, `INSERT INTO memberships (id, user_id, organization_id, name, job_title, status, created_at)
			VALUES ($1, $2, $3, $4, 'Clerk', 'active', $5)`, membership, user, m.organization, email, now)
	}
	if err == nil && department != "" {
		_, err = m.h.pool.Exec(ctx, `INSERT INTO department_assignments (id, membership_id, department_id, role, created_at)
			VALUES ($1, $2, $3, $4, $5)`, uuid.NewString(), membership, department, role, now)
	}
	if err != nil {
		t.Fatalf("seed person: %v", err)
	}
	return person{session: m.sessionFor(t, user), membership: membership}
}

func (m *member) sessionFor(t *testing.T, user string) string {
	t.Helper()
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatalf("random token: %v", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	if _, err := m.h.pool.Exec(context.Background(), `INSERT INTO sessions (token_hash, user_id, expires_at, active_organization_id)
		VALUES ($1, $2, $3, $4)`, hash[:], user, m.h.clock.Now().Add(memberLifetime), m.organization); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	return token
}

func (m *member) assignmentPath(department, membership string) string {
	return organizationURL + m.organization + departmentsPath + "/" + department + "/assignments/" + membership
}

func (m *member) assign(session, department, membership, role string) apiResponse {
	return m.h.request(http.MethodPut, m.assignmentPath(department, membership), session, `{"role":"`+role+`"}`)
}

func (m *member) unassign(session, department, membership string) apiResponse {
	return m.h.request(http.MethodDelete, m.assignmentPath(department, membership), session, "")
}

func (m *member) inviteTo(session, department, email, role string) apiResponse {
	return m.h.request(http.MethodPost, organizationURL+m.organization+invitationsPath, session,
		`{"email":"`+email+`","department_id":"`+department+`","role":"`+role+`"}`)
}

func (m *member) useEmailCodes(t *testing.T, email string) {
	t.Helper()
	if _, err := m.h.pool.Exec(context.Background(), `UPDATE users SET sealed_second_factor_secret = NULL WHERE email = $1`, email); err != nil {
		t.Fatalf("switch to email codes: %v", err)
	}
}

func (m *member) membershipIn(t *testing.T, organization string) string {
	t.Helper()
	var id string
	if err := m.h.pool.QueryRow(context.Background(), `SELECT ms.id::text FROM memberships ms JOIN users u ON u.id = ms.user_id
		WHERE u.email = $1 AND ms.organization_id = $2`, memberEmail, organization).Scan(&id); err != nil {
		t.Fatalf("membership in %s: %v", organization, err)
	}
	return id
}

func (m *member) adminOfAnotherOrganization(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	organization, user := m.otherOrganization(t), uuid.NewString()
	_, err := m.h.pool.Exec(ctx, `INSERT INTO users (id, email, password_hash, sealed_second_factor_secret)
		VALUES ($1, 'admin@vizinha.example', 'hash', 'sealed')`, user)
	if err == nil {
		_, err = m.h.pool.Exec(ctx, `INSERT INTO memberships (id, user_id, organization_id, name, job_title, organization_role, status, created_at)
			VALUES ($1, $2, $3, 'Vizinha', 'Admin', 'organization_admin', 'active', $4)`, uuid.NewString(), user, organization, m.h.clock.Now())
	}
	if err != nil {
		t.Fatalf("seed admin of another Organization: %v", err)
	}
}

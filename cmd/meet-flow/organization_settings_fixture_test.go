package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"testing"
	"time"

	"github.com/google/uuid"
)

func (m *member) colleagueSession(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	user := uuid.NewString()
	if _, err := m.h.pool.Exec(ctx, `INSERT INTO users (id, email, password_hash, sealed_second_factor_secret)
		VALUES ($1, 'colleague@exemplo.example', 'hash', 'sealed')`, user); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := m.h.pool.Exec(ctx, `INSERT INTO memberships (id, user_id, organization_id, name, job_title, status, created_at)
		VALUES ($1, $2, $3, 'Colleague', 'Clerk', 'active', $4)`, uuid.NewString(), user, m.organization, m.h.clock.Now()); err != nil {
		t.Fatalf("insert membership: %v", err)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatalf("random token: %v", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	if _, err := m.h.pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at, active_organization_id)
		VALUES ($1, $2, $3, $4)`, hash[:], user, m.h.clock.Now().Add(time.Hour), m.organization); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	return token
}

func (m *member) adminAuditCount(t *testing.T, action string) int {
	t.Helper()
	var count int
	err := m.h.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_records a JOIN users u ON u.id = a.actor_user_id
		WHERE a.organization_id = $1 AND a.action = $2 AND u.email = $3`, m.organization, action, memberEmail).Scan(&count)
	if err != nil {
		t.Fatalf("count audit records: %v", err)
	}
	return count
}

func (m *member) foreignDepartment(t *testing.T, organization string) string {
	t.Helper()
	id := uuid.NewString()
	if _, err := m.h.pool.Exec(context.Background(), `INSERT INTO departments (id, organization_id, name, code, created_at)
		VALUES ($1, $2, 'Saúde', '', $3)`, id, organization, m.h.clock.Now()); err != nil {
		t.Fatalf("insert department: %v", err)
	}
	return id
}

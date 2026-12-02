package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

func (h *harness) sessionOfOrdinaryUser() string {
	return h.sessionOfUser("ordinary@customer.example", false)
}

func (h *harness) sessionOfUser(email string, platformAdmin bool) string {
	h.t.Helper()
	ctx := context.Background()
	userID := uuid.NewString()
	_, err := h.pool.Exec(ctx,
		`INSERT INTO users (id, email, password_hash, sealed_second_factor_secret) VALUES ($1, $2, 'hash', 'sealed')`,
		userID, email)
	if err != nil {
		h.t.Fatalf("insert user: %v", err)
	}
	if platformAdmin {
		if _, err := h.pool.Exec(ctx, `INSERT INTO platform_admins (user_id) VALUES ($1)`, userID); err != nil {
			h.t.Fatalf("insert platform admin: %v", err)
		}
	} else {
		h.joinOwnOrganization(userID)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		h.t.Fatalf("random token: %v", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	_, err = h.pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hash[:], userID, h.clock.Now().Add(time.Hour))
	if err != nil {
		h.t.Fatalf("insert session: %v", err)
	}
	return token
}

func (h *harness) joinOwnOrganization(userID string) {
	h.t.Helper()
	ctx := context.Background()
	organization := uuid.NewString()
	_, err := h.pool.Exec(ctx, `INSERT INTO organizations (id, name, time_zone, contact_email, status, created_at)
		VALUES ($1, 'Customer', 'UTC', 'contact@customer.example', 'active', $2)`, organization, h.clock.Now())
	if err != nil {
		h.t.Fatalf("insert organization: %v", err)
	}
	_, err = h.pool.Exec(ctx, `INSERT INTO memberships (id, user_id, organization_id, name, job_title, status, created_at)
		VALUES ($1, $2, $3, 'Person', 'Clerk', 'active', $4)`, uuid.NewString(), userID, organization, h.clock.Now())
	if err != nil {
		h.t.Fatalf("insert membership: %v", err)
	}
}

func (h *harness) countRows(table string) int {
	h.t.Helper()
	var count int
	if err := h.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&count); err != nil {
		h.t.Fatalf("count %s: %v", table, err)
	}
	return count
}

func TestAcceptanceOnlyAPlatformAdminCanCreateAnOrganization(t *testing.T) {
	h := newHarness(t)
	h.createFirstAdmin()
	outsider := h.sessionOfOrdinaryUser()
	before := h.countRows("organizations")

	anonymous := h.request(http.MethodPost, "/organizations", "", newOrganizationBody)
	forbidden := h.request(http.MethodPost, "/organizations", outsider, newOrganizationBody)

	if anonymous.status != http.StatusUnauthorized {
		t.Errorf("anonymous status %d", anonymous.status)
	}
	if forbidden.status != http.StatusForbidden {
		t.Fatalf("ordinary user status %d: %s", forbidden.status, forbidden.body)
	}
	if code := forbidden.errorCode(t); code != "platform_admin_required" {
		t.Errorf("error code = %s", code)
	}
	if count := h.countRows("organizations"); count != before {
		t.Errorf("%d organizations were stored", count-before)
	}
}

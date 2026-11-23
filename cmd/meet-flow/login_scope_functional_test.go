package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/secretbox"
	"github.com/RenatoValentim/meet-flow/internal/totp"
)

const (
	otherEmail        = "other.person@nicfilms.example"
	insertUserFixture = `INSERT INTO users (id, email, password_hash, sealed_second_factor_secret)
		SELECT $1, $2, password_hash, $3 FROM users WHERE email = $4`
	insertAdminFixture = `INSERT INTO platform_admins (user_id) VALUES ($1)`
)

func (h *harness) insertOtherUser(isPlatformAdmin bool) []byte {
	h.t.Helper()
	ctx := context.Background()
	box, err := secretbox.New(bytes.Repeat([]byte{42}, secretbox.KeySize), rand.Reader)
	if err != nil {
		h.t.Fatalf("new box: %v", err)
	}
	id := uuid.NewString()
	secret := []byte("another twenty bytes")
	sealed, err := box.Seal(secret, []byte(id))
	if err != nil {
		h.t.Fatalf("seal: %v", err)
	}
	if _, err := h.pool.Exec(ctx, insertUserFixture, id, otherEmail, sealed, adminEmail); err != nil {
		h.t.Fatalf("insert user: %v", err)
	}
	if isPlatformAdmin {
		if _, err := h.pool.Exec(ctx, insertAdminFixture, id); err != nil {
			h.t.Fatalf("insert platform admin: %v", err)
		}
	}
	return secret
}

func TestFunctionalAUserWhoIsNotAPlatformAdminCannotLogIn(t *testing.T) {
	h := newHarness(t)
	h.createFirstAdmin()
	h.insertOtherUser(false)

	notAdmin := h.request(http.MethodPost, loginPath, "", credentialsBody(t, otherEmail, adminPassword))
	unknown := h.request(http.MethodPost, loginPath, "", credentialsBody(t, "nobody@nicfilms.example", adminPassword))

	if notAdmin.status != http.StatusUnauthorized {
		t.Fatalf("status %d: %s", notAdmin.status, notAdmin.body)
	}
	if string(notAdmin.body) != string(unknown.body) {
		t.Errorf("response differs from an unknown email: %s and %s", notAdmin.body, unknown.body)
	}
}

func TestFunctionalExhaustingOneLoginAttemptLeavesAnotherUsable(t *testing.T) {
	h := newHarness(t)
	secret := h.createFirstAdmin()
	exhausted := h.beginLogin()
	untouched := h.beginLogin()
	wrong := differentCode(h.code(secret))

	for range 5 {
		h.request(http.MethodPost, secondFactorPath, exhausted, codeBody(wrong))
	}

	res := h.request(http.MethodPost, secondFactorPath, untouched, codeBody(h.code(secret)))
	if res.status != http.StatusCreated {
		t.Fatalf("the other attempt was affected: status %d: %s", res.status, res.body)
	}
}

func TestFunctionalOneAdminsAcceptedCodeDoesNotConsumeAnothersStep(t *testing.T) {
	h := newHarness(t)
	secret := h.createFirstAdmin()
	otherSecret := h.insertOtherUser(true)
	step := totp.StepAt(h.clock.Now())
	h.logIn(secret)

	login := h.request(http.MethodPost, loginPath, "", credentialsBody(t, otherEmail, adminPassword))
	if login.status != http.StatusOK {
		t.Fatalf("other admin login status %d: %s", login.status, login.body)
	}
	attempt := login.field(t, "login_attempt_token")
	res := h.request(http.MethodPost, secondFactorPath, attempt, codeBody(totp.Code(otherSecret, step)))

	if res.status != http.StatusCreated {
		t.Fatalf("the other admin's code was refused: status %d: %s", res.status, res.body)
	}
}

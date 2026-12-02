package identity_test

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
	"github.com/RenatoValentim/meet-flow/internal/totp"
)

func TestComponentLoginStopsBeforeHashingOnceLimited(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.recentFailures = 50
	hashesBefore := f.hasher.verifications.Load()

	_, err := f.service.BeginLogin(context.Background(), "admin@example.com", "a sturdy passphrase 42")

	var limited *ratelimit.TooManyError
	if !errors.As(err, &limited) || f.hasher.verifications.Load() != hashesBefore {
		t.Fatalf("error %v, hashes %d", err, f.hasher.verifications.Load()-hashesBefore)
	}
}

func TestComponentAWrongPasswordIsCounted(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.hasher.matches = false

	if _, err := f.service.BeginLogin(context.Background(), "admin@example.com", "a sturdy passphrase 42"); !errors.Is(err, identity.ErrInvalidCredentials) || f.store.recorded != 3 {
		t.Fatalf("error %v, recorded %d", err, f.store.recorded)
	}
}

func TestComponentTheTenthSecondFactorFailureAlertsTheUser(t *testing.T) {
	alerts := &fakeRecoveries{}
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.claim.Email = "admin@example.com"
	first, second := validToken(t, f), validToken(t, f)
	f.store.recentFailures = 9
	service, err := identity.NewService(context.Background(), identity.Dependencies{
		Clock: fixedClock{f.now}, Randomness: rand.Reader, Hasher: f.hasher, Secrets: plainSecrets{},
		Credentials: f.store, Attempts: f.store, Sessions: f.store, Access: f.store, Limits: tenthFailure{f.store}, RecoveryMail: alerts,
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}

	if _, err := service.CompleteLogin(context.Background(), first, "000000"); !errors.Is(err, identity.ErrInvalidSecondFactorCode) {
		t.Fatalf("wrong code: %v", err)
	}
	if len(alerts.alerts) != 1 || alerts.alerts[0].To != "admin@example.com" {
		t.Fatalf("alerts %+v", alerts.alerts)
	}
	if _, err := service.CompleteLogin(context.Background(), second, totp.Code(f.secret, totp.StepAt(f.now))); err == nil {
		t.Fatal("the second factor was evaluated past the limit")
	}
}

type tenthFailure struct{ store *stubStore }

func (t tenthFailure) Recent(context.Context, ratelimit.Scope, string, time.Time) (ratelimit.Window, error) {
	return ratelimit.Window{Count: t.store.recentFailures + t.store.recorded, Oldest: time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)}, nil
}

func (t tenthFailure) Record(context.Context, ratelimit.Scope, string, time.Time) error {
	t.store.recorded++
	return nil
}

func TestComponentLoginLimitsCountTheThreatModelWindows(t *testing.T) {
	f := emailCodeFixture(t)

	if _, err := f.service.BeginLogin(context.Background(), "pessoa@example.com", "a sturdy passphrase 42"); err != nil {
		t.Fatalf("begin login: %v", err)
	}

	want := map[ratelimit.Scope]time.Duration{
		"login_failure_email_client": 15 * time.Minute,
		"login_failure_email":        time.Hour,
		"login_failure_client":       15 * time.Minute,
		"login_code_send_user":       15 * time.Minute,
	}
	for scope, window := range want {
		if got := f.now.Sub(f.store.windowStarts[scope]); got != window {
			t.Errorf("%s window = %v, want %v", scope, got, window)
		}
	}
}

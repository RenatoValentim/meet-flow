package identity_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func emailCodeFixture(t *testing.T) serviceFixture {
	t.Helper()
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.credentials = identity.Credentials{
		UserID: "user", Email: "pessoa@example.com", PasswordHash: "stored", SecondFactor: identity.SecondFactorEmailCode,
	}
	return f
}

func TestComponentAnEmailCodeUserIsSentASingleLoginCode(t *testing.T) {
	f := emailCodeFixture(t)

	issued, err := f.service.BeginLogin(context.Background(), "pessoa@example.com", "a sturdy passphrase 42")

	if err != nil || issued.SecondFactor != identity.SecondFactorEmailCode || len(f.store.loginCodes) != 1 {
		t.Fatalf("issued %+v, codes %d, error %v", issued, len(f.store.loginCodes), err)
	}
	sent := f.store.loginCodes[0]
	hash := sha256.Sum256([]byte(sent.Code))
	if sent.To != "pessoa@example.com" || len(sent.Code) != 6 || sent.ValidFor != 10*time.Minute ||
		string(f.store.attempt.EmailCodeHash) != string(hash[:]) {
		t.Fatalf("sent %+v, stored hash %x", sent, f.store.attempt.EmailCodeHash)
	}
}

func TestComponentAnAuthenticatorUserIsSentNoLoginCode(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.credentials.SecondFactor = identity.SecondFactorAuthenticatorApp

	if _, err := f.service.BeginLogin(context.Background(), "admin@example.com", "a sturdy passphrase 42"); err != nil ||
		len(f.store.loginCodes) != 0 || f.store.attempt.EmailCodeHash != nil {
		t.Fatalf("codes %d, error %v", len(f.store.loginCodes), err)
	}
}

func TestComponentLoginFailsWhenTheLoginCodeCannotBeSent(t *testing.T) {
	f := emailCodeFixture(t)
	f.store.mailErr = errStore

	if _, err := f.service.BeginLogin(context.Background(), "pessoa@example.com", "a sturdy passphrase 42"); !errors.Is(err, errStore) {
		t.Fatalf("error = %v", err)
	}
}

func TestComponentTheEmailedCodeCompletesLogin(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	hash := sha256.Sum256([]byte("730125"))
	f.store.notAdmin = true
	f.store.choices = []identity.OrganizationChoice{{ID: firstOrganization}}
	f.store.claim = identity.ClaimedTry{UserID: "user", EmailCodeHash: hash[:], TriesUsed: 1}

	if _, err := f.service.CompleteLogin(context.Background(), validToken(t, f), "730126"); !errors.Is(err, identity.ErrInvalidSecondFactorCode) {
		t.Fatalf("wrong code: error %v", err)
	}
	if issued, err := f.service.CompleteLogin(context.Background(), validToken(t, f), "730125"); err != nil ||
		issued.ActiveOrganization != firstOrganization {
		t.Fatalf("issued %+v, error %v", issued, err)
	}
}

func TestParseSecondFactor(t *testing.T) {
	cases := map[string]identity.SecondFactor{
		"": identity.SecondFactorAuthenticatorApp, "authenticator_app": identity.SecondFactorAuthenticatorApp,
		"email_code": identity.SecondFactorEmailCode,
	}
	for raw, want := range cases {
		if got, err := identity.ParseSecondFactor(raw); err != nil || got != want {
			t.Errorf("%q: %q, %v", raw, got, err)
		}
	}
	if _, err := identity.ParseSecondFactor("sms"); !errors.Is(err, identity.ErrInvalidSecondFactor) {
		t.Errorf("sms: error %v", err)
	}
}

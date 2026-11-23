package identity_test

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/totp"
)

func TestCompleteLoginRefusesAMalformedAttempt(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	_, err := f.service.CompleteLogin(context.Background(), "not-a-token", "123456")
	if !errors.Is(err, identity.ErrLoginAttemptEnded) {
		t.Fatalf("error = %v", err)
	}
}

func TestCompleteLoginReportsCollaboratorFailures(t *testing.T) {
	cases := map[string]func(*serviceFixture){
		"claim":   func(f *serviceFixture) { f.store.claimErr = errStore },
		"accept":  func(f *serviceFixture) { f.store.acceptErr = errStore },
		"promote": func(f *serviceFixture) { f.store.promoteErr = errStore },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, rand.Reader, plainSecrets{})
			attempt := validToken(t, f)
			breakIt(&f)
			_, err := f.service.CompleteLogin(context.Background(), attempt, totp.Code(f.secret, totp.StepAt(f.now)))
			if !errors.Is(err, errStore) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestCompleteLoginReportsAnUnreadableSecret(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{err: errStore})
	attempt := validToken(t, f)
	_, err := f.service.CompleteLogin(context.Background(), attempt, "123456")
	if !errors.Is(err, errStore) {
		t.Fatalf("error = %v", err)
	}
}

func TestCompleteLoginReportsAFailureToEndAnExhaustedAttempt(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	attempt := validToken(t, f)
	f.store.claim.TriesUsed = 5
	f.store.deleteErr = errStore
	wrong := "000000"
	if totp.Code(f.secret, totp.StepAt(f.now)) == wrong {
		wrong = "000001"
	}
	_, err := f.service.CompleteLogin(context.Background(), attempt, wrong)
	if !errors.Is(err, errStore) {
		t.Fatalf("error = %v", err)
	}
}

func TestCompleteLoginTreatsALostStepRaceAsARefusedCode(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	attempt := validToken(t, f)
	f.store.accepted = false
	_, err := f.service.CompleteLogin(context.Background(), attempt, totp.Code(f.secret, totp.StepAt(f.now)))
	if !errors.Is(err, identity.ErrInvalidSecondFactorCode) {
		t.Fatalf("error = %v", err)
	}
}

func TestCompleteLoginEndsWhenTheAttemptWasAlreadyPromoted(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	attempt := validToken(t, f)
	f.store.promoted = false
	_, err := f.service.CompleteLogin(context.Background(), attempt, totp.Code(f.secret, totp.StepAt(f.now)))
	if !errors.Is(err, identity.ErrLoginAttemptEnded) {
		t.Fatalf("error = %v", err)
	}
}

func TestCompleteLoginReportsBrokenRandomness(t *testing.T) {
	f := newFixture(t, &oneReadThenBroken{}, plainSecrets{})
	attempt := validToken(t, f)
	_, err := f.service.CompleteLogin(context.Background(), attempt, totp.Code(f.secret, totp.StepAt(f.now)))
	if !errors.Is(err, errStore) {
		t.Fatalf("error = %v", err)
	}
}

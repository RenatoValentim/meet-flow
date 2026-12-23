package identity_test

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func TestAUserWhoJustProvedBothFactorsStartsASessionWithANewToken(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.notAdmin = true
	f.store.promoted = true
	f.store.choices = []identity.OrganizationChoice{{ID: firstOrganization}}

	first, err := f.service.StartSession(context.Background(), "user-1")
	second, secondErr := f.service.StartSession(context.Background(), "user-1")

	if err != nil || secondErr != nil || first.Token == "" || first.Token == second.Token {
		t.Fatalf("tokens %q and %q, errors %v and %v", first.Token, second.Token, err, secondErr)
	}
	if first.ActiveOrganization != firstOrganization || !first.ExpiresAt.Equal(f.now.Add(30*24*time.Hour)) {
		t.Fatalf("issued %+v", first)
	}
	if f.store.attempt.User != "user-1" {
		t.Fatalf("attempt of %q", f.store.attempt.User)
	}
}

func TestStartingASessionReportsAStoreThatCannotKeepIt(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.notAdmin = true
	f.store.createErr = errors.New("disk")

	_, err := f.service.StartSession(context.Background(), "user-1")

	if !errors.Is(err, f.store.createErr) {
		t.Fatalf("error %v", err)
	}
}

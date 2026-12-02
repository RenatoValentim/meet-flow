package identity_test

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/totp"
)

const (
	firstOrganization  identity.OrganizationID = "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c"
	secondOrganization identity.OrganizationID = "c9f0f895-fb98-4b91-8f1e-2c3d4e5f6a7b"
)

func completeMemberLogin(t *testing.T, choices ...identity.OrganizationID) (serviceFixture, identity.IssuedToken, error) {
	t.Helper()
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.notAdmin = true
	for _, choice := range choices {
		f.store.choices = append(f.store.choices, identity.OrganizationChoice{ID: choice, Name: string(choice)})
	}
	issued, err := f.service.CompleteLogin(context.Background(), validToken(t, f), totp.Code(f.secret, totp.StepAt(f.now)))
	return f, issued, err
}

func TestAUserWithOneOrganizationStartsInItForThirtyDays(t *testing.T) {
	f, issued, err := completeMemberLogin(t, firstOrganization)
	if err != nil {
		t.Fatalf("complete login: %v", err)
	}

	if issued.ActiveOrganization != firstOrganization || f.store.started.ActiveOrganization != firstOrganization {
		t.Errorf("active organization %q, stored %q", issued.ActiveOrganization, f.store.started.ActiveOrganization)
	}
	if want := f.now.Add(30 * 24 * time.Hour); !issued.ExpiresAt.Equal(want) || !f.store.started.ExpiresAt.Equal(want) {
		t.Errorf("expires %v, want %v", issued.ExpiresAt, want)
	}
}

func TestAUserWithSeveralOrganizationsStartsWithoutOne(t *testing.T) {
	f, issued, err := completeMemberLogin(t, firstOrganization, secondOrganization)

	if err != nil || issued.ActiveOrganization != "" || f.store.started.ActiveOrganization != "" {
		t.Fatalf("issued %+v, error %v", issued, err)
	}
}

func TestAUserWhoBecameDormantDuringLoginGetsNoSession(t *testing.T) {
	_, _, err := completeMemberLogin(t)

	if !errors.Is(err, identity.ErrLoginAttemptEnded) {
		t.Fatalf("error = %v, want ErrLoginAttemptEnded", err)
	}
}

func TestAPlatformAdminSessionHasNoOrganizationAndLastsEightHours(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.choices = []identity.OrganizationChoice{{ID: firstOrganization}}

	issued, err := f.service.CompleteLogin(context.Background(), validToken(t, f), totp.Code(f.secret, totp.StepAt(f.now)))

	if err != nil || issued.ActiveOrganization != "" || !issued.ExpiresAt.Equal(f.now.Add(8*time.Hour)) {
		t.Fatalf("issued %+v, error %v", issued, err)
	}
}

func TestLoginFailsWhenAccessCannotBeRead(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.accessErr = errStore

	_, err := f.service.CompleteLogin(context.Background(), validToken(t, f), totp.Code(f.secret, totp.StepAt(f.now)))

	if !errors.Is(err, errStore) {
		t.Fatalf("error = %v", err)
	}
}

func TestChoosingAnOrganizationMakesItActive(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.session = identity.CurrentSession{UserID: "user"}
	f.store.chosen = true

	session, err := f.service.ChooseOrganization(context.Background(), validToken(t, f), string(secondOrganization))

	if err != nil || session.ActiveOrganization != secondOrganization || session.UserID != "user" {
		t.Fatalf("session %+v, error %v", session, err)
	}
}

func TestChoosingAnOrganizationOutOfReachIsNotFound(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.session = identity.CurrentSession{UserID: "user"}

	for _, raw := range []string{string(secondOrganization), "not-an-identifier", "8F14E45F-CEEA-467F-A0E6-9F0F5D6A1B2C"} {
		if _, err := f.service.ChooseOrganization(context.Background(), validToken(t, f), raw); !errors.Is(err, identity.ErrNotFound) {
			t.Errorf("choose %q: error %v, want ErrNotFound", raw, err)
		}
	}
}

func TestChoosingAnOrganizationNeedsAValidSession(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.sessionErr = identity.ErrNotFound

	if _, err := f.service.ChooseOrganization(context.Background(), validToken(t, f), string(firstOrganization)); !errors.Is(err, identity.ErrUnauthenticated) {
		t.Fatalf("error = %v", err)
	}
}

func TestChoosingAnOrganizationReportsAStoreFailure(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.chooseErr = errStore

	if _, err := f.service.ChooseOrganization(context.Background(), validToken(t, f), string(firstOrganization)); !errors.Is(err, errStore) {
		t.Fatalf("error = %v", err)
	}
}

func TestUsableOrganizationsReportsAStoreFailure(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.accessErr = errStore

	if _, err := f.service.UsableOrganizations(context.Background(), identity.CurrentSession{UserID: "user"}); !errors.Is(err, errStore) {
		t.Fatalf("error = %v", err)
	}
}

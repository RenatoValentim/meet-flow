package identity_test

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func TestUnknownEmailStillVerifiesAPassword(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	f.store.findErr = identity.ErrNotFound

	_, err := f.service.BeginLogin(context.Background(), "nobody@nicfilms.example", "long enough")

	if !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("error = %v", err)
	}
	if f.hasher.verifications.Load() != 1 {
		t.Errorf("verifications = %d, want 1", f.hasher.verifications.Load())
	}
}

func TestMalformedEmailStillVerifiesAPassword(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})

	_, err := f.service.BeginLogin(context.Background(), "not-an-email", "long enough")

	if !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("error = %v", err)
	}
	if f.hasher.verifications.Load() != 1 {
		t.Errorf("verifications = %d, want 1", f.hasher.verifications.Load())
	}
}

func TestPasswordOutsideTheLengthRuleIsNeverHashed(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})

	_, err := f.service.BeginLogin(context.Background(), "admin@nicfilms.example", "short")

	if !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("error = %v", err)
	}
	if f.hasher.verifications.Load() != 0 {
		t.Errorf("verifications = %d, want 0", f.hasher.verifications.Load())
	}
}

func TestNewServiceReportsAHashingFailure(t *testing.T) {
	_, err := identity.NewService(context.Background(), identity.Dependencies{
		Hasher: &countingHasher{hashErr: errStore},
	})
	if !errors.Is(err, errStore) {
		t.Fatalf("error = %v", err)
	}
}

func TestBeginLoginReportsCollaboratorFailures(t *testing.T) {
	cases := map[string]func(*serviceFixture){
		"find":   func(f *serviceFixture) { f.store.findErr = errStore },
		"verify": func(f *serviceFixture) { f.hasher.verifyErr = errStore },
		"create": func(f *serviceFixture) { f.store.createErr = errStore },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, rand.Reader, plainSecrets{})
			breakIt(&f)
			_, err := f.service.BeginLogin(context.Background(), "admin@nicfilms.example", "long enough")
			if !errors.Is(err, errStore) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestBeginLoginReportsBrokenRandomness(t *testing.T) {
	f := newFixture(t, brokenRandomness{}, plainSecrets{})
	_, err := f.service.BeginLogin(context.Background(), "admin@nicfilms.example", "long enough")
	if !errors.Is(err, errStore) {
		t.Fatalf("error = %v", err)
	}
}

func TestSessionOperationsRefuseAMalformedToken(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	if _, err := f.service.Authenticate(context.Background(), "nope"); !errors.Is(err, identity.ErrUnauthenticated) {
		t.Errorf("authenticate: %v", err)
	}
	if err := f.service.EndSession(context.Background(), "nope"); !errors.Is(err, identity.ErrUnauthenticated) {
		t.Errorf("end session: %v", err)
	}
}

func TestSessionOperationsReportStoreFailures(t *testing.T) {
	f := newFixture(t, rand.Reader, plainSecrets{})
	token := validToken(t, f)
	f.store.sessionErr = errStore
	f.store.endErr = errStore
	if _, err := f.service.Authenticate(context.Background(), token); !errors.Is(err, errStore) {
		t.Errorf("authenticate: %v", err)
	}
	if err := f.service.EndSession(context.Background(), token); !errors.Is(err, errStore) {
		t.Errorf("end session: %v", err)
	}
}

func TestCreateFirstPlatformAdminReportsCollaboratorFailures(t *testing.T) {
	good := identity.FirstPlatformAdminDependencies{
		Randomness: rand.Reader, Hasher: &countingHasher{}, Secrets: plainSecrets{}, Admins: &adminCreator{},
	}
	cases := map[string]func(*identity.FirstPlatformAdminDependencies){
		"id randomness": func(d *identity.FirstPlatformAdminDependencies) { d.Randomness = brokenRandomness{} },
		"secret randomness": func(d *identity.FirstPlatformAdminDependencies) {
			d.Randomness = &oneReadThenBroken{}
		},
		"seal":  func(d *identity.FirstPlatformAdminDependencies) { d.Secrets = plainSecrets{err: errStore} },
		"hash":  func(d *identity.FirstPlatformAdminDependencies) { d.Hasher = &countingHasher{hashErr: errStore} },
		"store": func(d *identity.FirstPlatformAdminDependencies) { d.Admins = &adminCreator{err: errStore} },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			deps := good
			breakIt(&deps)
			_, err := identity.CreateFirstPlatformAdmin(context.Background(), deps, "admin@nicfilms.example", "long enough")
			if !errors.Is(err, errStore) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

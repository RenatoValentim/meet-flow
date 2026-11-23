package organizations_test

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

var errStore = errors.New("store failure")

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type stubAdmins struct {
	admin bool
	err   error
}

func (s stubAdmins) IsPlatformAdmin(context.Context, identity.UserID) (bool, error) {
	return s.admin, s.err
}

type recordingStore struct {
	stored  []organizations.Organization
	records []audit.Record
	err     error
}

func (s *recordingStore) CreateOrganization(
	_ context.Context, organization organizations.Organization, record audit.Record,
) error {
	if s.err != nil {
		return s.err
	}
	s.stored = append(s.stored, organization)
	s.records = append(s.records, record)
	return nil
}

func (s *recordingStore) PlatformAuditRecords(context.Context, identity.UserID) ([]audit.Record, error) {
	return s.records, s.err
}

func newService(admins stubAdmins, store *recordingStore) *organizations.Service {
	return organizations.NewService(organizations.Dependencies{
		Clock:      fixedClock{now: time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)},
		Randomness: rand.Reader,
		Admins:     admins,
		Store:      store,
	})
}

func validInput() organizations.NewOrganization {
	return organizations.NewOrganization{
		Name:         "  Prefeitura de Exemplo  ",
		TimeZone:     "America/Sao_Paulo",
		ContactEmail: "contact@exemplo.example",
	}
}

func TestComponentCreateTrimsTheName(t *testing.T) {
	store := &recordingStore{}

	created, err := newService(stubAdmins{admin: true}, store).Create(context.Background(), "admin", validInput())

	if err != nil || created.Name != "Prefeitura de Exemplo" || len(store.stored) != 1 {
		t.Fatalf("created %+v, error %v, stored %d", created, err, len(store.stored))
	}
}

func TestComponentCreateRejectsInvalidInput(t *testing.T) {
	tests := map[string]struct {
		change func(*organizations.NewOrganization)
		want   error
	}{
		"empty name":        {func(i *organizations.NewOrganization) { i.Name = "   " }, organizations.ErrInvalidName},
		"name too long":     {func(i *organizations.NewOrganization) { i.Name = strings.Repeat("a", 121) }, organizations.ErrInvalidName},
		"unknown time zone": {func(i *organizations.NewOrganization) { i.TimeZone = "Mars/Base" }, organizations.ErrInvalidTimeZone},
		"empty time zone":   {func(i *organizations.NewOrganization) { i.TimeZone = "" }, organizations.ErrInvalidTimeZone},
		"local time zone":   {func(i *organizations.NewOrganization) { i.TimeZone = "Local" }, organizations.ErrInvalidTimeZone},
		"bad contact":       {func(i *organizations.NewOrganization) { i.ContactEmail = "not an email" }, identity.ErrInvalidEmail},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			store := &recordingStore{}
			input := validInput()
			test.change(&input)

			_, err := newService(stubAdmins{admin: true}, store).Create(context.Background(), "admin", input)

			if !errors.Is(err, test.want) {
				t.Errorf("error = %v, want %v", err, test.want)
			}
			if len(store.stored) != 0 {
				t.Errorf("%d organizations were stored", len(store.stored))
			}
		})
	}
}

func TestComponentCreateAcceptsANameOfExactlyTheLimit(t *testing.T) {
	input := validInput()
	input.Name = strings.Repeat("a", 120)

	_, err := newService(stubAdmins{admin: true}, &recordingStore{}).Create(context.Background(), "admin", input)

	if err != nil {
		t.Errorf("error = %v", err)
	}
}

func TestComponentCreateCountsCharactersNotBytes(t *testing.T) {
	input := validInput()
	input.Name = strings.Repeat("ã", 120)

	_, err := newService(stubAdmins{admin: true}, &recordingStore{}).Create(context.Background(), "admin", input)

	if err != nil {
		t.Errorf("error = %v", err)
	}
}

func TestComponentCreateReportsInfrastructureFailures(t *testing.T) {
	t.Run("admin check", func(t *testing.T) {
		_, err := newService(stubAdmins{err: errStore}, &recordingStore{}).Create(context.Background(), "admin", validInput())
		if !errors.Is(err, errStore) {
			t.Errorf("error = %v", err)
		}
	})
	t.Run("store", func(t *testing.T) {
		_, err := newService(stubAdmins{admin: true}, &recordingStore{err: errStore}).Create(context.Background(), "admin", validInput())
		if !errors.Is(err, errStore) {
			t.Errorf("error = %v", err)
		}
	})
}

func TestComponentCreateRefusesNonAdminsWithoutStoring(t *testing.T) {
	store := &recordingStore{}

	_, err := newService(stubAdmins{}, store).Create(context.Background(), "someone", validInput())

	if !errors.Is(err, organizations.ErrPlatformAdminRequired) || len(store.stored) != 0 {
		t.Errorf("error = %v, stored %d", err, len(store.stored))
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errStore }

func TestComponentCreateReportsRandomnessFailure(t *testing.T) {
	service := organizations.NewService(organizations.Dependencies{
		Clock: fixedClock{}, Randomness: failingReader{}, Admins: stubAdmins{admin: true}, Store: &recordingStore{},
	})

	_, err := service.Create(context.Background(), "admin", validInput())

	if !errors.Is(err, errStore) {
		t.Errorf("error = %v", err)
	}
}

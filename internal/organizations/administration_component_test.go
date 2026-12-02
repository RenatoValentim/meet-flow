package organizations_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func TestComponentAnAdminChangesTheSettingsWithAnAuditRecord(t *testing.T) {
	store := &administrationStore{}

	changed, err := newAdministration(store).ChangeSettings(context.Background(), admin(), activeOrganization,
		organizations.Settings{Name: "  Prefeitura  ", TimeZone: "America/Manaus"})

	if err != nil || changed.Name != "Prefeitura" || store.settings.TimeZone != "America/Manaus" {
		t.Fatalf("changed %+v, error %v", changed, err)
	}
	requireRecord(t, store, audit.ActionOrganizationSettingsChanged)
}

func TestComponentSettingsAreValidated(t *testing.T) {
	cases := map[string]struct {
		settings organizations.Settings
		want     error
	}{
		"empty name":   {organizations.Settings{Name: " ", TimeZone: "UTC"}, organizations.ErrInvalidName},
		"bad timezone": {organizations.Settings{Name: "Prefeitura", TimeZone: "Mars/Base"}, organizations.ErrInvalidTimeZone},
	}
	for name, c := range cases {
		store := &administrationStore{}
		_, err := newAdministration(store).ChangeSettings(context.Background(), admin(), activeOrganization, c.settings)
		if !errors.Is(err, c.want) || len(store.records) != 0 {
			t.Errorf("%s: error %v, records %d", name, err, len(store.records))
		}
	}
}

func TestComponentAnAdminCreatesADepartmentWithAnAuditRecord(t *testing.T) {
	store := &administrationStore{}

	created, err := newAdministration(store).CreateDepartment(context.Background(), admin(), activeOrganization,
		organizations.DepartmentInput{Name: " Saúde ", Code: " SMS "})

	if err != nil || created.Name != "Saúde" || created.Code != "SMS" || created.ID == "" ||
		created.Organization != activeOrganization || store.departments[0] != created {
		t.Fatalf("created %+v, error %v", created, err)
	}
	requireRecord(t, store, audit.ActionDepartmentCreated)
}

func TestComponentAnAdminChangesADepartmentWithAnAuditRecord(t *testing.T) {
	store := &administrationStore{}

	changed, err := newAdministration(store).ChangeDepartment(context.Background(), admin(), activeOrganization,
		someDepartment, organizations.DepartmentInput{Name: "Atenção Primária"})

	if err != nil || changed.ID != someDepartment || changed.Code != "" || store.departments[0] != changed {
		t.Fatalf("changed %+v, error %v", changed, err)
	}
	requireRecord(t, store, audit.ActionDepartmentChanged)
}

func TestComponentDepartmentsAreValidated(t *testing.T) {
	cases := map[string]struct {
		input organizations.DepartmentInput
		want  error
	}{
		"empty name":    {organizations.DepartmentInput{Name: "  "}, organizations.ErrInvalidDepartmentName},
		"long name":     {organizations.DepartmentInput{Name: strings.Repeat("a", 121)}, organizations.ErrInvalidDepartmentName},
		"long code":     {organizations.DepartmentInput{Name: "Saúde", Code: strings.Repeat("c", 21)}, organizations.ErrInvalidDepartmentCode},
		"longest valid": {organizations.DepartmentInput{Name: strings.Repeat("a", 120), Code: strings.Repeat("c", 20)}, nil},
	}
	for name, c := range cases {
		_, err := newAdministration(&administrationStore{}).CreateDepartment(context.Background(), admin(),
			activeOrganization, c.input)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
}

func TestComponentAMalformedDepartmentIsNotFound(t *testing.T) {
	for _, raw := range []string{"saude", strings.ToUpper(someDepartment)} {
		_, err := newAdministration(&administrationStore{}).ChangeDepartment(context.Background(), admin(),
			activeOrganization, raw, organizations.DepartmentInput{Name: "Saúde"})
		if !errors.Is(err, organizations.ErrDepartmentNotFound) {
			t.Errorf("%q: error %v", raw, err)
		}
	}
}

func requireRecord(t *testing.T, store *administrationStore, action audit.Action) {
	t.Helper()
	if len(store.records) != 1 {
		t.Fatalf("%d records, want 1", len(store.records))
	}
	record := store.records[0]
	if record.Action != action || record.Actor != "admin" || record.OrganizationID != string(activeOrganization) ||
		record.ID == "" || record.OccurredAt.IsZero() {
		t.Fatalf("record %+v", record)
	}
}

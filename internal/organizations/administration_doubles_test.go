package organizations_test

import (
	"context"
	"crypto/rand"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	activeOrganization organizations.ID = "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c"
	otherOrganization  organizations.ID = "c9f0f895-fb98-4b91-8f1e-2c3d4e5f6a7b"
	someDepartment                      = "45c48cce-2e2d-4fbd-a5c1-0a1b2c3d4e5f"
)

type administrationStore struct {
	notAdmin    bool
	err         error
	changeErr   error
	settings    organizations.Settings
	departments []organizations.Department
	records     []audit.Record
}

func (s *administrationStore) IsOrganizationAdmin(context.Context, organizations.Member) (bool, error) {
	return !s.notAdmin, s.err
}

func (s *administrationStore) ChangeSettings(
	_ context.Context, id organizations.ID, settings organizations.Settings, record audit.Record,
) (organizations.Organization, error) {
	s.settings = settings
	s.records = append(s.records, record)
	return organizations.Organization{ID: id, Name: settings.Name, TimeZone: settings.TimeZone}, s.changeErr
}

func (s *administrationStore) CreateDepartment(
	_ context.Context, department organizations.Department, record audit.Record,
) error {
	s.departments = append(s.departments, department)
	s.records = append(s.records, record)
	return s.changeErr
}

func (s *administrationStore) ChangeDepartment(
	_ context.Context, department organizations.Department, record audit.Record,
) error {
	s.departments = append(s.departments, department)
	s.records = append(s.records, record)
	return s.changeErr
}

func (s *administrationStore) Departments(context.Context, organizations.ID) ([]organizations.Department, error) {
	return s.departments, s.changeErr
}

func newAdministration(store *administrationStore) *organizations.Administration {
	return organizations.NewAdministration(organizations.AdministrationDependencies{
		Clock:      fixedClock{now: time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)},
		Randomness: rand.Reader,
		Store:      store,
		Statuses:   store,
	})
}

func admin() organizations.Member {
	return organizations.Member{User: "admin", Organization: activeOrganization}
}

func (s *administrationStore) SetDepartmentStatus(
	_ context.Context, department organizations.Department, _ time.Time, record audit.Record,
) error {
	s.departments = append(s.departments, department)
	s.records = append(s.records, record)
	return s.changeErr
}

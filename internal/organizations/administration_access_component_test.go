package organizations_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

type administrationCall func(a *organizations.Administration, member organizations.Member, id organizations.ID) error

func administrationCalls() map[string]administrationCall {
	ctx := context.Background()
	department := organizations.DepartmentInput{Name: "Saúde"}
	return map[string]administrationCall{
		"settings": func(a *organizations.Administration, m organizations.Member, id organizations.ID) error {
			_, err := a.ChangeSettings(ctx, m, id, organizations.Settings{Name: "Prefeitura", TimeZone: "UTC"})
			return err
		},
		"create": func(a *organizations.Administration, m organizations.Member, id organizations.ID) error {
			_, err := a.CreateDepartment(ctx, m, id, department)
			return err
		},
		"change": func(a *organizations.Administration, m organizations.Member, id organizations.ID) error {
			_, err := a.ChangeDepartment(ctx, m, id, someDepartment, department)
			return err
		},
		"list": func(a *organizations.Administration, m organizations.Member, id organizations.ID) error {
			_, err := a.Departments(ctx, m, id)
			return err
		},
	}
}

func TestComponentOnlyAnAdminOfTheActiveOrganizationAdministersIt(t *testing.T) {
	cases := map[string]struct {
		store  administrationStore
		member organizations.Member
		target organizations.ID
		want   error
	}{
		"no active organization": {member: organizations.Member{User: "admin"}, target: activeOrganization,
			want: organizations.ErrActiveOrganizationRequired},
		"another organization": {store: administrationStore{notAdmin: true}, member: admin(), target: otherOrganization,
			want: organizations.ErrNotFound},
		"not an admin":  {store: administrationStore{notAdmin: true}, member: admin(), target: activeOrganization, want: organizations.ErrOrganizationAdminRequired},
		"store failure": {store: administrationStore{err: errStore}, member: admin(), target: activeOrganization, want: errStore},
	}
	for name, c := range cases {
		for operation, call := range administrationCalls() {
			store := c.store
			if err := call(newAdministration(&store), c.member, c.target); !errors.Is(err, c.want) {
				t.Errorf("%s, %s: error %v, want %v", name, operation, err, c.want)
			}
			if len(store.records) != 0 {
				t.Errorf("%s, %s: a refused change was stored", name, operation)
			}
		}
	}
}

func TestComponentAdministrationReportsStoreFailures(t *testing.T) {
	for operation, call := range administrationCalls() {
		if err := call(newAdministration(&administrationStore{changeErr: errStore}), admin(), activeOrganization); !errors.Is(err, errStore) {
			t.Errorf("%s: error %v", operation, err)
		}
	}
}

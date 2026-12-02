package organizations_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func TestComponentAnAdminInactivatesAndReactivatesADepartment(t *testing.T) {
	cases := map[string]audit.Action{"inactive": audit.ActionDepartmentInactivated, "active": audit.ActionDepartmentReactivated}
	for status, action := range cases {
		store := &administrationStore{}
		got, err := newAdministration(store).ChangeDepartmentStatus(context.Background(), admin(), activeOrganization, someDepartment, status)
		if err != nil || string(got) != status || store.departments[0].ID != someDepartment ||
			store.departments[0].Organization != activeOrganization {
			t.Errorf("%s: %q, %v", status, got, err)
		}
		requireRecord(t, store, action)
	}
}

func TestComponentADepartmentStatusChangeIsRefused(t *testing.T) {
	cases := map[string]struct {
		store      administrationStore
		department string
		status     string
		want       error
	}{
		"not an admin":  {administrationStore{notAdmin: true}, someDepartment, "inactive", organizations.ErrOrganizationAdminRequired},
		"bad status":    {administrationStore{}, someDepartment, "archived", organizations.ErrInvalidDepartmentStatus},
		"bad id":        {administrationStore{}, "x", "inactive", organizations.ErrDepartmentNotFound},
		"store refusal": {administrationStore{changeErr: organizations.ErrDepartmentNameTaken}, someDepartment, "active", organizations.ErrDepartmentNameTaken},
	}
	for name, c := range cases {
		store := c.store
		if _, err := newAdministration(&store).ChangeDepartmentStatus(context.Background(), admin(), activeOrganization, c.department, c.status); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
}

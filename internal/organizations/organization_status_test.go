package organizations_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

type statusStore struct {
	from, to organizations.Status
	record   audit.Record
	err      error
}

func (s *statusStore) MoveOrganizationStatus(_ context.Context, _ organizations.ID, from, to organizations.Status, record audit.Record) error {
	s.from, s.to, s.record = from, to, record
	return s.err
}

func statusService(admin bool, store *statusStore) *organizations.Service {
	service := newService(stubAdmins{admin: admin}, &recordingStore{})
	service.Statuses = store
	return service
}

func TestComponentAPlatformAdminSuspendsAndReactivatesAnOrganization(t *testing.T) {
	cases := map[string]struct {
		from   organizations.Status
		action audit.Action
	}{
		"suspended": {organizations.StatusActive, audit.ActionOrganizationSuspended},
		"active":    {organizations.StatusSuspended, audit.ActionOrganizationReactivated},
	}
	for status, c := range cases {
		store := &statusStore{}
		got, err := statusService(true, store).ChangeStatus(context.Background(), "platform", activeOrganization, status)
		if err != nil || string(got) != status || store.from != c.from || store.record.Action != c.action ||
			store.record.OrganizationID != string(activeOrganization) || store.record.Actor != "platform" {
			t.Errorf("%s: %q, %+v, %v", status, got, store, err)
		}
	}
}

func TestComponentAnOrganizationStatusChangeIsRefused(t *testing.T) {
	cases := map[string]struct {
		admin  bool
		store  statusStore
		id     organizations.ID
		status string
		want   error
	}{
		"not a platform admin": {false, statusStore{}, activeOrganization, "suspended", organizations.ErrPlatformAdminRequired},
		"bad status":           {true, statusStore{}, activeOrganization, "deleted", organizations.ErrInvalidOrganizationStatus},
		"bad id":               {true, statusStore{}, "x", "suspended", organizations.ErrNotFound},
		"store refusal":        {true, statusStore{err: organizations.ErrOrganizationStatusUnchanged}, activeOrganization, "active", organizations.ErrOrganizationStatusUnchanged},
	}
	for name, c := range cases {
		store := c.store
		if _, err := statusService(c.admin, &store).ChangeStatus(context.Background(), "platform", c.id, c.status); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
}

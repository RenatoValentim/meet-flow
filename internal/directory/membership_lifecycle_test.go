package directory_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func TestComponentMembershipStatusChangesFollowTheLifecycle(t *testing.T) {
	cases := map[string]struct {
		from   []directory.MembershipStatus
		action audit.Action
	}{
		"suspended": {[]directory.MembershipStatus{directory.MembershipActive}, audit.ActionMembershipSuspended},
		"active":    {[]directory.MembershipStatus{directory.MembershipSuspended}, audit.ActionMembershipReactivated},
		"ended":     {[]directory.MembershipStatus{directory.MembershipActive, directory.MembershipSuspended}, audit.ActionMembershipEnded},
	}
	for status, c := range cases {
		f := newFixture(t)
		got, err := f.service.ChangeMembershipStatus(context.Background(), organizationAdmin(), activeOrganization, someMembership, status)
		if err != nil || string(got) != status || !slices.Equal(f.people.from, c.from) || f.people.records[0].Action != c.action {
			t.Errorf("%s: got %q, from %v, error %v", status, got, f.people.from, err)
		}
	}
}

func TestComponentAMembershipStatusChangeIsRefused(t *testing.T) {
	cases := map[string]struct {
		setUp      func(f *fixture)
		membership string
		status     string
		want       error
	}{
		"not an admin":  {func(f *fixture) { f.members.notAdmin = true }, someMembership, "ended", organizations.ErrOrganizationAdminRequired},
		"bad status":    {nil, someMembership, "deleted", directory.ErrInvalidMembershipStatus},
		"bad member":    {nil, "x", "ended", directory.ErrMembershipNotFound},
		"store refusal": {func(f *fixture) { f.people.err = directory.ErrMembershipEnded }, someMembership, "active", directory.ErrMembershipEnded},
	}
	for name, c := range cases {
		f := newFixture(t)
		if c.setUp != nil {
			c.setUp(f)
		}
		if _, err := f.service.ChangeMembershipStatus(context.Background(), organizationAdmin(), activeOrganization, c.membership, c.status); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
}

func TestComponentAnEndDateMustBeInTheFuture(t *testing.T) {
	f := newFixture(t)
	now := f.clock.Now()
	past, future := now, now.Add(time.Second)

	if err := f.service.SetMembershipEndDate(context.Background(), organizationAdmin(), activeOrganization, someMembership, &past); !errors.Is(err, directory.ErrInvalidEndDate) {
		t.Errorf("now: %v", err)
	}
	if err := f.service.SetMembershipEndDate(context.Background(), organizationAdmin(), activeOrganization, someMembership, &future); err != nil ||
		f.people.endsAt == nil || !f.people.endsAt.Equal(future) || f.people.records[0].Action != audit.ActionMembershipEndDateSet {
		t.Errorf("future: %v", err)
	}
	if err := f.service.SetMembershipEndDate(context.Background(), organizationAdmin(), activeOrganization, someMembership, nil); err != nil || f.people.endsAt != nil {
		t.Errorf("clear: %v", err)
	}
	if err := f.service.SetMembershipEndDate(context.Background(), organizationAdmin(), activeOrganization, "x", nil); !errors.Is(err, directory.ErrMembershipNotFound) {
		t.Errorf("bad member: %v", err)
	}
	f.members.notAdmin = true
	if err := f.service.SetMembershipEndDate(context.Background(), organizationAdmin(), activeOrganization, someMembership, nil); !errors.Is(err, organizations.ErrOrganizationAdminRequired) {
		t.Errorf("not an admin: %v", err)
	}
	f.members.notAdmin, f.people.err = false, errInfrastructure
	if err := f.service.SetMembershipEndDate(context.Background(), organizationAdmin(), activeOrganization, someMembership, nil); !errors.Is(err, errInfrastructure) {
		t.Errorf("store failure: %v", err)
	}
}

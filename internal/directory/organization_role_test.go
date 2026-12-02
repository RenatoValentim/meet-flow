package directory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func freshAdmin(f *fixture) organizations.Member {
	member := organizationAdmin()
	member.SecondFactorAt = f.clock.Now().Add(-15 * time.Minute)
	return member
}

func TestComponentAnAdminChangesAnOrganizationRole(t *testing.T) {
	for _, role := range []string{"organization_admin", "organization_auditor", ""} {
		f := newFixture(t)
		got, err := f.service.ChangeOrganizationRole(context.Background(), freshAdmin(f), activeOrganization, someMembership, role)
		if err != nil || string(got) != role || f.people.records[0].Action != audit.ActionOrganizationRoleChanged {
			t.Errorf("%q: role %q, error %v", role, got, err)
		}
	}
}

func TestComponentAnOrganizationRoleChangeIsRefused(t *testing.T) {
	cases := map[string]struct {
		setUp      func(f *fixture, m *organizations.Member)
		membership string
		role       string
		want       error
	}{
		"not an admin":  {setUp: func(f *fixture, _ *organizations.Member) { f.members.notAdmin = true }, membership: someMembership, want: organizations.ErrOrganizationAdminRequired},
		"stale factor":  {setUp: func(f *fixture, m *organizations.Member) { m.SecondFactorAt = m.SecondFactorAt.Add(-time.Second) }, membership: someMembership, want: directory.ErrRecentSecondFactorRequired},
		"bad role":      {membership: someMembership, role: "collaborator", want: directory.ErrInvalidOrganizationRole},
		"bad member":    {membership: "x", want: directory.ErrMembershipNotFound},
		"store refusal": {setUp: func(f *fixture, _ *organizations.Member) { f.people.err = directory.ErrAuditorHoldsNoDepartment }, membership: someMembership, want: directory.ErrAuditorHoldsNoDepartment},
	}
	for name, c := range cases {
		f := newFixture(t)
		member := freshAdmin(f)
		if c.setUp != nil {
			c.setUp(f, &member)
		}
		if _, err := f.service.ChangeOrganizationRole(context.Background(), member, activeOrganization, c.membership, c.role); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
}

func TestComponentOnlyAdminsAndAuditorsReadAuditRecords(t *testing.T) {
	cases := map[string]struct {
		actor directory.Actor
		want  error
	}{
		"admin":   {directory.Actor{OrganizationAdmin: true}, nil},
		"auditor": {directory.Actor{OrganizationAuditor: true}, nil},
		"manager": {managerOfHealth(), directory.ErrAccessDenied},
	}
	for name, c := range cases {
		f := newFixture(t)
		f.people.actor = c.actor
		if _, err := f.service.AuditRecords(context.Background(), organizationAdmin(), activeOrganization); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v", name, err)
		}
	}
	f := newFixture(t)
	if _, err := f.service.AuditRecords(context.Background(), organizationAdmin(), "other"); !errors.Is(err, organizations.ErrNotFound) {
		t.Errorf("other organization: %v", err)
	}
	if _, err := f.service.AuditRecords(context.Background(), organizations.Member{User: "u"}, activeOrganization); !errors.Is(err, organizations.ErrActiveOrganizationRequired) {
		t.Errorf("no active organization: %v", err)
	}
	f.people.err = errInfrastructure
	if _, err := f.service.AuditRecords(context.Background(), organizationAdmin(), activeOrganization); !errors.Is(err, errInfrastructure) {
		t.Errorf("store failure: %v", err)
	}
	f.people.actorErr = errInfrastructure
	if _, err := f.service.AuditRecords(context.Background(), organizationAdmin(), activeOrganization); !errors.Is(err, errInfrastructure) {
		t.Errorf("actor failure: %v", err)
	}
}

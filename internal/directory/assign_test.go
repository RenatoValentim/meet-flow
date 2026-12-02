package directory_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const someMembership = "d3d94468-02a4-4b3c-9d2e-1f0a2b3c4d5e"

func target() directory.AssignmentTarget {
	return directory.AssignmentTarget{Department: healthDepartment, Membership: someMembership}
}

func managerOfHealth() directory.Actor {
	return directory.Actor{Departments: map[organizations.DepartmentID]directory.Role{healthDepartment: directory.RoleDepartmentManager}}
}

func TestComponentAnAdminPlacesAMembershipWithAnAuditRecord(t *testing.T) {
	f := newFixture(t)
	f.people.owner = "someone else"

	assignment, err := f.service.Assign(context.Background(), organizationAdmin(), activeOrganization, target(), "department_reader")

	if err != nil || assignment.Role != directory.RoleDepartmentReader || assignment.ID == "" || len(f.people.saved) != 1 ||
		f.people.records[0].Action != audit.ActionDepartmentAssignmentChanged || len(f.mailer.notices) != 0 {
		t.Fatalf("assignment %+v, error %v, notices %d", assignment, err, len(f.mailer.notices))
	}
}

func TestComponentAnAdminWhoPlacesThemselvesNoticesTheManagers(t *testing.T) {
	f := newFixture(t)
	f.people.owner = "admin"
	f.people.notice = directory.ManagerNotice{Department: "Saúde", Managers: []identity.Email{"a@example.com", "b@example.com"}}

	if _, err := f.service.Assign(context.Background(), organizationAdmin(), activeOrganization, target(), "collaborator"); err != nil {
		t.Fatalf("error %v", err)
	}
	if len(f.mailer.notices) != 2 || f.mailer.notices[1].To != "b@example.com" || f.mailer.notices[0].Department != "Saúde" {
		t.Fatalf("notices %+v", f.mailer.notices)
	}
}

func TestComponentAnAssignmentIsRefused(t *testing.T) {
	cases := map[string]struct {
		setUp  func(f *fixture)
		target directory.AssignmentTarget
		role   string
		want   error
	}{
		"manager":        {setUp: func(f *fixture) { f.people.actor = managerOfHealth() }, target: target(), role: "collaborator", want: directory.ErrAccessDenied},
		"bad role":       {target: target(), role: "organization_admin", want: directory.ErrInvalidDepartmentRole},
		"bad membership": {target: directory.AssignmentTarget{Department: healthDepartment, Membership: "x"}, role: "collaborator", want: directory.ErrMembershipNotFound},
		"bad department": {target: directory.AssignmentTarget{Department: "x", Membership: someMembership}, role: "collaborator", want: organizations.ErrDepartmentNotFound},
		"actor failure":  {setUp: func(f *fixture) { f.people.actorErr = errInfrastructure }, target: target(), role: "collaborator", want: errInfrastructure},
		"store failure":  {setUp: func(f *fixture) { f.people.err = errInfrastructure }, target: target(), role: "collaborator", want: errInfrastructure},
		"notice failure": {setUp: func(f *fixture) {
			f.people.owner = "admin"
			f.people.notice.Managers = []identity.Email{"a@example.com"}
			f.mailer.err = errInfrastructure
		}, target: target(), role: "collaborator", want: errInfrastructure},
	}
	for name, c := range cases {
		f := newFixture(t)
		if c.setUp != nil {
			c.setUp(f)
		}
		if _, err := f.service.Assign(context.Background(), organizationAdmin(), activeOrganization, c.target, c.role); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
}

func TestComponentAManagerRemovesOnlyCollaboratorsAndReaders(t *testing.T) {
	cases := map[directory.Role]error{
		directory.RoleCollaborator: nil, directory.RoleDepartmentReader: nil, directory.RoleDepartmentManager: directory.ErrAccessDenied,
	}
	for role, want := range cases {
		f := newFixture(t)
		f.people.actor, f.people.role = managerOfHealth(), role
		err := f.service.Unassign(context.Background(), organizationAdmin(), activeOrganization, target())
		if !errors.Is(err, want) || (want == nil && (len(f.people.removed) != 1 || f.people.records[0].Action != audit.ActionDepartmentAssignmentRemoved)) {
			t.Errorf("%s: error %v, removed %d", role, err, len(f.people.removed))
		}
	}
}

func TestComponentAnUnassignmentIsRefused(t *testing.T) {
	cases := map[string]struct {
		setUp func(f *fixture)
		want  error
	}{
		"collaborator": {setUp: func(f *fixture) { f.people.actor = directory.Actor{} }, want: directory.ErrAccessDenied},
		"not placed":   {setUp: func(f *fixture) { f.people.err = directory.ErrAssignmentNotFound }, want: directory.ErrAssignmentNotFound},
		"other org":    {want: organizations.ErrNotFound},
	}
	for name, c := range cases {
		f := newFixture(t)
		if c.setUp != nil {
			c.setUp(f)
		}
		id := activeOrganization
		if c.setUp == nil {
			id = "another"
		}
		if err := f.service.Unassign(context.Background(), organizationAdmin(), id, target()); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
}

func TestComponentDepartmentPeopleAndOwnProfile(t *testing.T) {
	f := newFixture(t)
	f.people.people = []directory.Person{{Name: "Ana"}}
	f.people.profile = directory.Profile{Name: "Ana"}

	people, err := f.service.DepartmentPeople(context.Background(), organizationAdmin(), activeOrganization, healthDepartment)
	if err != nil || len(people) != 1 {
		t.Fatalf("people %v, error %v", people, err)
	}
	profile, err := f.service.OwnProfile(context.Background(), organizationAdmin(), activeOrganization)
	if err != nil || profile.Name != "Ana" {
		t.Fatalf("profile %+v, error %v", profile, err)
	}
	f.people.err = errInfrastructure
	if _, err := f.service.DepartmentPeople(context.Background(), organizationAdmin(), activeOrganization, healthDepartment); !errors.Is(err, errInfrastructure) {
		t.Errorf("people error %v", err)
	}
	if _, err := f.service.OwnProfile(context.Background(), organizationAdmin(), activeOrganization); !errors.Is(err, errInfrastructure) {
		t.Errorf("profile error %v", err)
	}
	if _, err := f.service.OwnProfile(context.Background(), organizations.Member{User: "u"}, activeOrganization); !errors.Is(err, organizations.ErrActiveOrganizationRequired) {
		t.Errorf("no active organization: %v", err)
	}
	if _, err := f.service.OwnProfile(context.Background(), organizationAdmin(), "other"); !errors.Is(err, organizations.ErrNotFound) {
		t.Errorf("other organization: %v", err)
	}
	if _, err := f.service.DepartmentPeople(context.Background(), organizationAdmin(), activeOrganization, "x"); !errors.Is(err, organizations.ErrDepartmentNotFound) {
		t.Errorf("bad department: %v", err)
	}
}

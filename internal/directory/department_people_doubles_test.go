package directory_test

import (
	"context"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

type fakePeople struct {
	actor    directory.Actor
	actorErr error
	err      error
	owner    identity.UserID
	role     directory.Role
	saved    []directory.Assignment
	removed  []directory.Assignment
	records  []audit.Record
	notice   directory.ManagerNotice
	people   []directory.Person
	profile  directory.Profile
	status   directory.MembershipStatus
	from     []directory.MembershipStatus
	endsAt   *time.Time
}

func (f *fakePeople) ActorOf(context.Context, organizations.Member) (directory.Actor, error) {
	return f.actor, f.actorErr
}

func (f *fakePeople) SaveAssignment(
	_ context.Context, _ organizations.ID, assignment directory.Assignment, record audit.Record,
) (identity.UserID, error) {
	f.saved = append(f.saved, assignment)
	f.records = append(f.records, record)
	return f.owner, f.err
}

func (f *fakePeople) AssignmentRole(
	context.Context, organizations.ID, organizations.DepartmentID, directory.MembershipID,
) (directory.Role, error) {
	return f.role, f.err
}

func (f *fakePeople) RemoveAssignment(_ context.Context, _ organizations.ID, assignment directory.Assignment, record audit.Record) error {
	f.removed = append(f.removed, assignment)
	f.records = append(f.records, record)
	return f.err
}

func (f *fakePeople) DepartmentPeople(context.Context, organizations.ID, organizations.DepartmentID) ([]directory.Person, error) {
	return f.people, f.err
}

func (f *fakePeople) ManagerNotice(context.Context, organizations.ID, organizations.DepartmentID) (directory.ManagerNotice, error) {
	return f.notice, f.err
}

func (f *fakePeople) Profile(context.Context, organizations.Member) (directory.Profile, error) {
	return f.profile, f.err
}

func (f *fakePeople) SetOrganizationRole(
	_ context.Context, _ organizations.ID, _ directory.MembershipID, role directory.Role, record audit.Record,
) error {
	f.role = role
	f.records = append(f.records, record)
	return f.err
}

func (f *fakePeople) OrganizationAuditRecords(context.Context, organizations.ID) ([]audit.Record, error) {
	return f.records, f.err
}

func (f *fakePeople) SetMembershipStatus(
	_ context.Context, _ organizations.ID, _ directory.MembershipID, status directory.MembershipStatus,
	from []directory.MembershipStatus, record audit.Record,
) error {
	f.status, f.from = status, from
	f.records = append(f.records, record)
	return f.err
}

func (f *fakePeople) SetMembershipEndDate(
	_ context.Context, _ organizations.ID, _ directory.MembershipID, endsAt *time.Time, record audit.Record,
) error {
	f.endsAt = endsAt
	f.records = append(f.records, record)
	return f.err
}

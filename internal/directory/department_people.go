package directory

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Assignment places a Membership in a Department with a role.
type Assignment struct {
	ID         string
	Membership MembershipID
	Department organizations.DepartmentID
	Role       Role
}

// Person is a Membership placed in a Department.
type Person struct {
	Membership MembershipID
	Name       string
	JobTitle   string
	Role       Role
}

// ManagerNotice is what Department Managers are told when an Organization Admin places themselves in
// their Department.
type ManagerNotice struct {
	Department string
	Managers   []identity.Email
}

// AssignmentStore keeps Department Assignments within the active Organization.
type AssignmentStore interface {
	// SaveAssignment places or moves the open Membership with record and returns its User. It returns
	// ErrMembershipNotFound when the Membership or Department is not visible.
	SaveAssignment(ctx context.Context, organization organizations.ID, assignment Assignment, record audit.Record) (identity.UserID, error)
	// AssignmentRole returns ErrAssignmentNotFound when the Membership is not in the Department.
	AssignmentRole(ctx context.Context, organization organizations.ID, department organizations.DepartmentID, membership MembershipID) (Role, error)
	// RemoveAssignment returns ErrAssignmentNotFound when the Membership is not in the Department.
	RemoveAssignment(ctx context.Context, organization organizations.ID, assignment Assignment, record audit.Record) error
	// DepartmentPeople returns the open Memberships of the Department ordered by name.
	DepartmentPeople(ctx context.Context, organization organizations.ID, department organizations.DepartmentID) ([]Person, error)
	// ManagerNotice returns the Department's name and the emails of its active Department Managers.
	ManagerNotice(ctx context.Context, organization organizations.ID, department organizations.DepartmentID) (ManagerNotice, error)
}

// ActorReader tells what a Membership may do in the active Organization.
type ActorReader interface {
	// ActorOf returns the Organization role and Department roles of member's active Membership.
	ActorOf(ctx context.Context, member organizations.Member) (Actor, error)
}

func (s *Service) authorizeAccess(ctx context.Context, member organizations.Member, id organizations.ID, request AccessRequest) error {
	if member.Organization == "" {
		return organizations.ErrActiveOrganizationRequired
	}
	if id != member.Organization {
		return organizations.ErrNotFound
	}
	actor, err := s.Actors.ActorOf(ctx, member)
	if err != nil {
		return fmt.Errorf("read actor: %w", err)
	}
	if !Allows(actor, request) {
		return ErrAccessDenied
	}
	return nil
}

func parseMembershipID(raw string) (MembershipID, error) {
	parsed, err := uuid.Parse(raw)
	if err != nil || parsed.String() != raw {
		return "", ErrMembershipNotFound
	}
	return MembershipID(raw), nil
}

// DepartmentPeople lists the people of a Department of Organization id for an Organization Admin or
// one of its Department Managers. It returns ErrAccessDenied to anyone else.
func (s *Service) DepartmentPeople(ctx context.Context, member organizations.Member, id organizations.ID, rawDepartment string) ([]Person, error) {
	department, err := organizations.ParseDepartmentID(rawDepartment)
	if err != nil {
		return nil, err
	}
	if err := s.authorizeAccess(ctx, member, id, AccessRequest{Action: ActionViewPeople, Department: department}); err != nil {
		return nil, err
	}
	people, err := s.Assignments.DepartmentPeople(ctx, id, department)
	if err != nil {
		return nil, fmt.Errorf("list department people: %w", err)
	}
	return people, nil
}

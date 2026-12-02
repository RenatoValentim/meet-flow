package directory

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// AssignmentNoticeMessage tells a Department Manager that an Organization Admin placed themselves in
// their Department.
type AssignmentNoticeMessage struct {
	To         identity.Email
	Department string
}

// AssignmentTarget names a Membership in a Department.
type AssignmentTarget struct {
	Department string
	Membership string
}

// Assign places a Membership of Organization id in a Department with rawRole, or changes its role
// there, on behalf of an Organization Admin. When the admin places themselves, the Department's
// Managers are told. It returns ErrAccessDenied, ErrInvalidDepartmentRole,
// organizations.ErrDepartmentNotFound, or ErrMembershipNotFound.
func (s *Service) Assign(
	ctx context.Context, member organizations.Member, id organizations.ID, target AssignmentTarget, rawRole string,
) (Assignment, error) {
	assignment, err := parseAssignment(target)
	if err != nil {
		return Assignment{}, err
	}
	if assignment.Role, err = ParseDepartmentRole(rawRole); err != nil {
		return Assignment{}, err
	}
	request := AccessRequest{Action: ActionAssign, Department: assignment.Department, Role: assignment.Role}
	if err := s.authorizeAccess(ctx, member, id, request); err != nil {
		return Assignment{}, err
	}
	ids, err := s.newIDs(2)
	if err != nil {
		return Assignment{}, err
	}
	assignment.ID = ids[0]
	record := audit.Record{ID: ids[1], Actor: member.User, Action: audit.ActionDepartmentAssignmentChanged,
		OrganizationID: string(id), OccurredAt: s.Clock.Now()}
	user, err := s.Assignments.SaveAssignment(ctx, id, assignment, record)
	if err != nil {
		return Assignment{}, fmt.Errorf("save assignment: %w", err)
	}
	if user == member.User {
		return assignment, s.noticeManagers(ctx, id, assignment.Department)
	}
	return assignment, nil
}

func parseAssignment(target AssignmentTarget) (Assignment, error) {
	department, err := organizations.ParseDepartmentID(target.Department)
	if err != nil {
		return Assignment{}, err
	}
	membership, err := parseMembershipID(target.Membership)
	if err != nil {
		return Assignment{}, err
	}
	return Assignment{Department: department, Membership: membership}, nil
}

func (s *Service) noticeManagers(ctx context.Context, id organizations.ID, department organizations.DepartmentID) error {
	notice, err := s.Assignments.ManagerNotice(ctx, id, department)
	if err != nil {
		return fmt.Errorf("read department managers: %w", err)
	}
	for _, manager := range notice.Managers {
		message := AssignmentNoticeMessage{To: manager, Department: notice.Department}
		if err := s.Mailer.SendAssignmentNotice(ctx, message); err != nil {
			return fmt.Errorf("notify department manager: %w", err)
		}
	}
	return nil
}

// Unassign removes a Membership of Organization id from a Department. An Organization Admin removes
// anyone; a Department Manager removes only Collaborators and Department Readers of their own
// Department. It returns ErrAccessDenied or ErrAssignmentNotFound.
func (s *Service) Unassign(ctx context.Context, member organizations.Member, id organizations.ID, target AssignmentTarget) error {
	assignment, err := parseAssignment(target)
	if err != nil {
		return err
	}
	view := AccessRequest{Action: ActionViewPeople, Department: assignment.Department}
	if err := s.authorizeAccess(ctx, member, id, view); err != nil {
		return err
	}
	if assignment.Role, err = s.Assignments.AssignmentRole(ctx, id, assignment.Department, assignment.Membership); err != nil {
		return fmt.Errorf("read assignment: %w", err)
	}
	remove := AccessRequest{Action: ActionRemove, Department: assignment.Department, Role: assignment.Role}
	if err := s.authorizeAccess(ctx, member, id, remove); err != nil {
		return err
	}
	ids, err := s.newIDs(1)
	if err != nil {
		return err
	}
	record := audit.Record{ID: ids[0], Actor: member.User, Action: audit.ActionDepartmentAssignmentRemoved,
		OrganizationID: string(id), OccurredAt: s.Clock.Now()}
	if err := s.Assignments.RemoveAssignment(ctx, id, assignment, record); err != nil {
		return fmt.Errorf("remove assignment: %w", err)
	}
	return nil
}

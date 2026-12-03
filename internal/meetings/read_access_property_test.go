package meetings_test

import (
	"testing"
	"testing/quick"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

type reader struct {
	Role         uint8
	InDepartment bool
	Auditor      bool
	Organizer    bool
	Participant  bool
	Confidential bool
}

func departmentRoles() []directory.Role {
	return []directory.Role{"", directory.RoleDepartmentManager, directory.RoleCollaborator, directory.RoleDepartmentReader}
}

func (r reader) role() directory.Role {
	if !r.InDepartment {
		return ""
	}
	roles := departmentRoles()
	return roles[int(r.Role)%len(roles)]
}

func (r reader) allowed() bool {
	actor := meetings.Actor{Membership: actorMembership, OrganizationAuditor: r.Auditor}
	if r.role() != "" {
		actor.Departments = map[organizations.DepartmentID]directory.Role{ownDepartment: r.role()}
	}
	request := meetings.AccessRequest{
		Action: meetings.ActionRead, Department: ownDepartment, Organizer: someoneElse, Confidential: r.Confidential,
	}
	if r.Organizer {
		request.Organizer = actorMembership
	}
	if r.Participant {
		request.Participants = []directory.MembershipID{someoneElse, actorMembership}
	}
	return meetings.Allows(actor, request)
}

func (r reader) normal() reader {
	r.Confidential = false
	return r
}

func (r reader) confidential() reader {
	r.Confidential = true
	return r
}

func check(t *testing.T, property func(reader) bool) {
	t.Helper()
	if err := quick.Check(property, &quick.Config{MaxCount: 2000}); err != nil {
		t.Error(err)
	}
}

func TestComponentANormalMeetingIsReadByTheOrganizerParticipantsTheDepartmentAndTheAuditor(t *testing.T) {
	check(t, func(r reader) bool {
		r = r.normal()
		want := r.Organizer || r.Participant || r.role() != "" || r.Auditor
		return r.allowed() == want
	})
}

func TestComponentAConfidentialMeetingIsReadOnlyByTheOrganizerParticipantsAndDepartmentManagers(t *testing.T) {
	check(t, func(r reader) bool {
		r = r.confidential()
		want := r.Organizer || r.Participant || r.role() == directory.RoleDepartmentManager
		return r.allowed() == want
	})
}

func TestComponentAConfidentialMeetingIsNeverReadByCollaboratorsDepartmentReadersOrTheAuditorAlone(t *testing.T) {
	check(t, func(r reader) bool {
		r = r.confidential()
		r.Organizer, r.Participant = false, false
		r.InDepartment = r.InDepartment && r.role() != directory.RoleDepartmentManager
		return !r.allowed()
	})
}

func TestComponentMarkingAMeetingConfidentialNeverGrantsAccess(t *testing.T) {
	check(t, func(r reader) bool {
		return !r.confidential().allowed() || r.normal().allowed()
	})
}

func TestComponentThePlacementOfAnotherDepartmentGrantsNothingOnAConfidentialMeeting(t *testing.T) {
	check(t, func(r reader) bool {
		actor := meetings.Actor{
			Membership: actorMembership, OrganizationAuditor: r.Auditor,
			Departments: map[organizations.DepartmentID]directory.Role{otherDepartment: directory.RoleDepartmentManager},
		}
		request := meetings.AccessRequest{
			Action: meetings.ActionRead, Department: ownDepartment, Organizer: someoneElse, Confidential: true,
			Participants: []directory.MembershipID{someoneElse},
		}
		return !meetings.Allows(actor, request)
	})
}

// Package meetings owns meetings, the people who may create and read them, and their lifecycle.
package meetings

import (
	"slices"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Action is something a Membership may do to a meeting.
type Action string

// ActionCreate creates a meeting in a Department.
const ActionCreate Action = "create"

// ActionRead reads a meeting.
const ActionRead Action = "read"

// Actor is what the Access policy knows about a Membership in the active Organization.
type Actor struct {
	Membership          directory.MembershipID
	OrganizationAuditor bool
	Departments         map[organizations.DepartmentID]directory.Role
}

// AccessRequest is an action on a meeting of a Department. Organizer, Participants, and Confidential
// describe the meeting being read: its Meeting Organizer, the Memberships of its internal
// participants, and whether it is a Confidential Meeting.
type AccessRequest struct {
	Action       Action
	Department   organizations.DepartmentID
	Organizer    directory.MembershipID
	Participants []directory.MembershipID
	Confidential bool
}

// Allows is the single Access policy for meetings. It denies anything it does not explicitly allow
// (CA-02). Only a Department Manager or Collaborator of the Department creates a meeting there. The
// Meeting Organizer, its internal participants, everyone placed in the meeting's Department, and the
// Organization Auditor read a meeting; a Confidential Meeting is read only by the Meeting Organizer,
// its internal participants, and the Department Managers of its Department. An Organization Admin or
// Platform Admin has no access of their own.
func Allows(actor Actor, request AccessRequest) bool {
	role := actor.Departments[request.Department]
	switch request.Action {
	case ActionCreate:
		return role == directory.RoleDepartmentManager || role == directory.RoleCollaborator
	case ActionRead:
		return isInvolved(actor, request) || canReadByPlacement(actor, role, request.Confidential)
	default:
		return false
	}
}

func isOrganizer(actor Actor, request AccessRequest) bool {
	return actor.Membership != "" && actor.Membership == request.Organizer
}

// CanRead reports whether actor may read meeting. It is the one read rule: Read and List both
// apply it, so a change to who reads a meeting changes both.
func CanRead(actor Actor, meeting Meeting) bool {
	return Allows(actor, AccessRequest{Action: ActionRead, Department: meeting.Department, Organizer: meeting.Organizer,
		Confidential: meeting.Confidential,
	})
}

func isInvolved(actor Actor, request AccessRequest) bool {
	return isOrganizer(actor, request) || isParticipant(actor, request)
}

func isParticipant(actor Actor, request AccessRequest) bool {
	return actor.Membership != "" && slices.Contains(request.Participants, actor.Membership)
}

func canReadByPlacement(actor Actor, role directory.Role, confidential bool) bool {
	if confidential {
		return role == directory.RoleDepartmentManager
	}
	return actor.OrganizationAuditor || role != ""
}

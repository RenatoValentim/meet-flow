// Package meetings owns meetings, the people who may create and read them, and their lifecycle.
package meetings

import (
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Action is something a Membership may do to a meeting.
type Action string

// ActionCreate creates a meeting in a Department.
const ActionCreate Action = "create"

// ActionRead reads a meeting.
const ActionRead Action = "read"

// ActionEdit changes the details of a meeting.
const ActionEdit Action = "edit"

// ActionCancel cancels a meeting.
const ActionCancel Action = "cancel"

// ActionAddParticipant adds a participant to a meeting.
const ActionAddParticipant Action = "add_participant"

// ActionStart starts recording a meeting.
const ActionStart Action = "start"

// Actor is what the Access policy knows about a Membership in the active Organization.
type Actor struct {
	Membership          directory.MembershipID
	OrganizationAuditor bool
	Departments         map[organizations.DepartmentID]directory.Role
}

// AccessRequest is an action on a meeting of a Department. Organizer is the Meeting Organizer of the
// meeting, Participant tells whether the actor is one of its internal participants, and Confidential
// whether it is a Confidential Meeting.
type AccessRequest struct {
	Action       Action
	Department   organizations.DepartmentID
	Organizer    directory.MembershipID
	Participant  bool
	Confidential bool
}

// Allows is the single Access policy for meetings. It denies anything it does not explicitly allow
// (CA-02). Only a Department Manager or Collaborator of the Department creates a meeting there. The
// Meeting Organizer, its internal participants, everyone placed in the meeting's Department, and the
// Organization Auditor read a meeting; a Confidential Meeting is read only by the Meeting Organizer,
// its internal participants, and the Department Managers of its Department. Only the Meeting
// Organizer adds participants, and only while holding a Department Manager or Collaborator Assignment
// in its Department, starts recording. Only the Meeting Organizer and the Department Managers of the
// meeting's Department edit or cancel it. An Organization Admin or Platform Admin has no access of
// their own.
func Allows(actor Actor, request AccessRequest) bool {
	role := actor.Departments[request.Department]
	switch request.Action {
	case ActionCreate:
		return createsMeetings(role)
	case ActionRead:
		return isOrganizer(actor, request) || request.Participant || canReadByPlacement(actor, role, request.Confidential)
	default:
		return allowsChange(actor, request, role)
	}
}

func allowsChange(actor Actor, request AccessRequest, role directory.Role) bool {
	switch request.Action {
	case ActionAddParticipant:
		return isOrganizer(actor, request)
	case ActionStart:
		return isOrganizer(actor, request) && createsMeetings(role)
	case ActionEdit, ActionCancel:
		return role == directory.RoleDepartmentManager || isOrganizer(actor, request)
	default:
		return false
	}
}

func isOrganizer(actor Actor, request AccessRequest) bool {
	return actor.Membership != "" && actor.Membership == request.Organizer
}

// CanRead reports whether actor, an internal participant of meeting when participant is true, may
// read meeting. It is the one read rule: Read and List both
// apply it, so a change to who reads a meeting changes both.
func CanRead(actor Actor, meeting Meeting, participant bool) bool {
	return Allows(actor, AccessRequest{
		Action: ActionRead, Department: meeting.Department, Organizer: meeting.Organizer,
		Participant: participant, Confidential: meeting.Confidential,
	})
}

func canReadByPlacement(actor Actor, role directory.Role, confidential bool) bool {
	if confidential {
		return role == directory.RoleDepartmentManager
	}
	return actor.OrganizationAuditor || role != ""
}

func createsMeetings(role directory.Role) bool {
	return role == directory.RoleDepartmentManager || role == directory.RoleCollaborator
}

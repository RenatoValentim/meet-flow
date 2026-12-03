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

// ActionAddParticipant adds a participant to a meeting.
const ActionAddParticipant Action = "add_participant"

// Actor is what the Access policy knows about a Membership in the active Organization.
type Actor struct {
	Membership          directory.MembershipID
	OrganizationAuditor bool
	Departments         map[organizations.DepartmentID]directory.Role
}

// AccessRequest is an action on a meeting of a Department. Organizer is the Meeting Organizer of the
// meeting being read. Participant tells whether the actor is an internal participant of it.
type AccessRequest struct {
	Action      Action
	Department  organizations.DepartmentID
	Organizer   directory.MembershipID
	Participant bool
}

// Allows is the single Access policy for meetings. It denies anything it does not explicitly allow
// (CA-02). Only a Department Manager or Collaborator of the Department creates a meeting there. The
// Meeting Organizer, everyone placed in the meeting's Department, the internal participants, and the
// Organization Auditor read it. Only the Meeting Organizer adds participants. An Organization Admin or Platform Admin has no access of their own.
func Allows(actor Actor, request AccessRequest) bool {
	role := actor.Departments[request.Department]
	switch request.Action {
	case ActionCreate:
		return role == directory.RoleDepartmentManager || role == directory.RoleCollaborator
	case ActionRead:
		return actor.OrganizationAuditor || role != "" || isOrganizer(actor, request) || request.Participant
	case ActionAddParticipant:
		return isOrganizer(actor, request)
	default:
		return false
	}
}

func isOrganizer(actor Actor, request AccessRequest) bool {
	return actor.Membership != "" && actor.Membership == request.Organizer
}

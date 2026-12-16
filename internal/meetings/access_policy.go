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

// ActionRemoveParticipant removes a participant from a meeting.
const ActionRemoveParticipant Action = "remove_participant"

// ActionStart starts recording a meeting.
const ActionStart Action = "start"

// ActionPause pauses the recording of a meeting.
const ActionPause Action = "pause"

// ActionResume resumes the recording of a paused meeting.
const ActionResume Action = "resume"

// ActionSendAudio sends audio chunks of a meeting that is recording.
const ActionSendAudio Action = "send_audio"

// ActionFinish finishes the recording of a meeting.
const ActionFinish Action = "finish"

// ActionDiscardAudio discards the audio of a finished recording.
const ActionDiscardAudio Action = "discard_audio"

// ActionTakeOver continues the recording of a meeting on another device.
const ActionTakeOver Action = "take_over"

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

// Allows is the single Access policy for meetings: it reports whether actor may perform request. It
// denies anything it does not explicitly allow (CA-02), including an unknown Action. It decides from
// the Department roles in actor, which the caller reads again on every request, so a person who loses
// a Department Assignment loses the powers it gave at once (ACC-4).
//
//   - ActionCreate: a Department Manager or Collaborator of request.Department.
//   - ActionRead: the Meeting Organizer, an internal participant (request.Participant), and everyone
//     placed in request.Department. The Organization Auditor also reads, except a Confidential
//     Meeting, which only the Meeting Organizer, its internal participants, and the Department
//     Managers of its Department read.
//   - ActionEdit, ActionCancel, ActionAddParticipant, ActionRemoveParticipant: the Department
//     Managers of request.Department, and the Meeting Organizer while holding a Department Manager or
//     Collaborator Assignment in request.Department.
//   - ActionStart: only the Meeting Organizer, while holding a Department Manager or Collaborator
//     Assignment in request.Department.
//   - ActionPause, ActionResume, ActionSendAudio, ActionTakeOver, ActionDiscardAudio: the same as ActionStart.
//   - ActionFinish: the same as ActionEdit, so a Department Manager finishes a recording its Organizer
//     forgot.
//
// An Organization Admin or Platform Admin has no access of their own. Allows judges the person and the
// meeting only; whether the state of the meeting accepts the action is for the caller.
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
	placedOrganizer := isOrganizer(actor, request) && createsMeetings(role)
	switch request.Action {
	case ActionStart, ActionPause, ActionResume, ActionSendAudio, ActionTakeOver, ActionDiscardAudio:
		return placedOrganizer
	case ActionEdit, ActionCancel, ActionAddParticipant, ActionRemoveParticipant, ActionFinish:
		return role == directory.RoleDepartmentManager || placedOrganizer
	default:
		return false
	}
}

func isOrganizer(actor Actor, request AccessRequest) bool {
	return actor.Membership != "" && actor.Membership == request.Organizer
}

// CanRead reports whether actor may read meeting. participant tells whether actor is an internal
// participant of meeting, which the Actor alone cannot say. It applies the ActionRead rule of Allows,
// and is the one read rule: Read and List both call it, so a change to who reads a meeting changes
// both.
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

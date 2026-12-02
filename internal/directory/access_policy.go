package directory

import "github.com/RenatoValentim/meet-flow/internal/organizations"

// AccessAction is something a Membership may do to the people of a Department.
type AccessAction string

// ActionInvite invites a person to a Department with a role.
const ActionInvite AccessAction = "invite"

// ActionAssign places a Membership in a Department with a role, or changes that role.
const ActionAssign AccessAction = "assign"

// ActionRemove removes a Membership's Department Assignment.
const ActionRemove AccessAction = "remove"

// ActionViewPeople lists the people of a Department.
const ActionViewPeople AccessAction = "view_people"

// Actor is what the Access policy knows about a Membership in the active Organization.
type Actor struct {
	OrganizationAdmin   bool
	OrganizationAuditor bool
	Departments         map[organizations.DepartmentID]Role
}

// AccessRequest is an action on a Department. Role is the role granted, or the role of the
// Department Assignment being removed.
type AccessRequest struct {
	Action     AccessAction
	Department organizations.DepartmentID
	Role       Role
}

// Allows is the single Access policy for the people of Departments. It denies anything it does not
// explicitly allow (CA-02). An Organization Admin manages every Department. A Department Manager
// views the people of their own Department and invites or removes only Collaborators and Department
// Readers there. An Organization Auditor views the people of every Department. Nobody else manages or
// views people.
func Allows(actor Actor, request AccessRequest) bool {
	if actor.OrganizationAdmin {
		return adminAllows(request)
	}
	if actor.OrganizationAuditor && request.Action == ActionViewPeople {
		return true
	}
	if actor.Departments[request.Department] != RoleDepartmentManager {
		return false
	}
	switch request.Action {
	case ActionViewPeople:
		return true
	case ActionInvite, ActionRemove:
		return request.Role == RoleCollaborator || request.Role == RoleDepartmentReader
	default:
		return false
	}
}

func adminAllows(request AccessRequest) bool {
	switch request.Action {
	case ActionViewPeople:
		return true
	case ActionInvite, ActionAssign, ActionRemove:
		return request.Role != RoleOrganizationAdmin
	default:
		return false
	}
}

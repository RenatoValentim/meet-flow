package directory_test

import (
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	ownDepartment   organizations.DepartmentID = "own"
	otherDepartment organizations.DepartmentID = "other"
)

func departmentRoles() []directory.Role {
	return []directory.Role{"", directory.RoleDepartmentManager, directory.RoleCollaborator, directory.RoleDepartmentReader}
}

func everyActor() []directory.Actor {
	var actors []directory.Actor
	for _, standing := range []directory.Actor{{}, {OrganizationAdmin: true}, {OrganizationAuditor: true}} {
		for _, own := range departmentRoles() {
			for _, other := range departmentRoles() {
				roles := map[organizations.DepartmentID]directory.Role{}
				if own != "" {
					roles[ownDepartment] = own
				}
				if other != "" {
					roles[otherDepartment] = other
				}
				standing.Departments = roles
				actors = append(actors, standing)
			}
		}
	}
	return actors
}

func everyRequest() []directory.AccessRequest {
	actions := []directory.AccessAction{
		directory.ActionInvite, directory.ActionAssign, directory.ActionRemove, directory.ActionViewPeople, "unknown",
	}
	var requests []directory.AccessRequest
	for _, action := range actions {
		for _, department := range []organizations.DepartmentID{ownDepartment, otherDepartment, "missing"} {
			for _, role := range append(departmentRoles(), directory.RoleOrganizationAdmin) {
				requests = append(requests, directory.AccessRequest{Action: action, Department: department, Role: role})
			}
		}
	}
	return requests
}

func isKnownAction(action directory.AccessAction) bool {
	switch action {
	case directory.ActionInvite, directory.ActionAssign, directory.ActionRemove, directory.ActionViewPeople:
		return true
	default:
		return false
	}
}

func managerMayGrant(request directory.AccessRequest) bool {
	switch request.Action {
	case directory.ActionViewPeople:
		return true
	case directory.ActionInvite, directory.ActionRemove:
		return request.Role == directory.RoleCollaborator || request.Role == directory.RoleDepartmentReader
	default:
		return false
	}
}

func expectedDecision(actor directory.Actor, request directory.AccessRequest) bool {
	if !isKnownAction(request.Action) {
		return false
	}
	if actor.OrganizationAdmin {
		return request.Action == directory.ActionViewPeople || request.Role != directory.RoleOrganizationAdmin
	}
	if actor.OrganizationAuditor && request.Action == directory.ActionViewPeople {
		return true
	}
	return actor.Departments[request.Department] == directory.RoleDepartmentManager && managerMayGrant(request)
}

func TestPropertyAnAuditorOnlyEverViews(t *testing.T) {
	for _, actor := range everyActor() {
		for _, request := range everyRequest() {
			manages := actor.Departments[request.Department] == directory.RoleDepartmentManager
			if actor.OrganizationAuditor && !manages && request.Action != directory.ActionViewPeople && directory.Allows(actor, request) {
				t.Errorf("auditor %+v may %+v", actor, request)
			}
		}
	}
}

func TestPropertyTheAccessPolicyMatchesTheAgreedMatrix(t *testing.T) {
	for _, actor := range everyActor() {
		for _, request := range everyRequest() {
			if got, want := directory.Allows(actor, request), expectedDecision(actor, request); got != want {
				t.Errorf("actor %+v, request %+v: allowed %v, want %v", actor, request, got, want)
			}
		}
	}
}

func TestPropertyNoOneButAnAdminEverGrantsOrRemovesADepartmentManager(t *testing.T) {
	for _, actor := range everyActor() {
		for _, request := range everyRequest() {
			touchesManager := request.Role == directory.RoleDepartmentManager && request.Action != directory.ActionViewPeople
			if touchesManager && !actor.OrganizationAdmin && directory.Allows(actor, request) {
				t.Errorf("actor %+v may %+v", actor, request)
			}
		}
	}
}

func TestPropertyNonAdminsActOnlyInTheDepartmentTheyManage(t *testing.T) {
	for _, actor := range everyActor() {
		for _, request := range everyRequest() {
			manages := actor.Departments[request.Department] == directory.RoleDepartmentManager
			viewing := actor.OrganizationAuditor && request.Action == directory.ActionViewPeople
			if !actor.OrganizationAdmin && !manages && !viewing && directory.Allows(actor, request) {
				t.Errorf("actor %+v may %+v", actor, request)
			}
		}
	}
}

func TestPropertyOnlyAnAdminPlacesAMembershipInADepartment(t *testing.T) {
	for _, actor := range everyActor() {
		for _, request := range everyRequest() {
			if request.Action == directory.ActionAssign && !actor.OrganizationAdmin && directory.Allows(actor, request) {
				t.Errorf("actor %+v may %+v", actor, request)
			}
		}
	}
}

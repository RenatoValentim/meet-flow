package meetings_test

import (
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	ownDepartment   organizations.DepartmentID = "own"
	otherDepartment organizations.DepartmentID = "other"
	actorMembership directory.MembershipID     = "actor"
	someoneElse     directory.MembershipID     = "someone-else"
)

func actorIn(role directory.Role) meetings.Actor {
	return meetings.Actor{
		Membership:  actorMembership,
		Departments: map[organizations.DepartmentID]directory.Role{ownDepartment: role},
	}
}

func actorOnlyIn(department organizations.DepartmentID, role directory.Role) meetings.Actor {
	return meetings.Actor{
		Membership:  actorMembership,
		Departments: map[organizations.DepartmentID]directory.Role{department: role},
	}
}

func TestComponentOnlyAManagerOrCollaboratorOfTheDepartmentMayCreate(t *testing.T) {
	cases := map[string]struct {
		actor meetings.Actor
		want  bool
	}{
		"department manager":            {actorIn(directory.RoleDepartmentManager), true},
		"collaborator":                  {actorIn(directory.RoleCollaborator), true},
		"department reader":             {actorIn(directory.RoleDepartmentReader), false},
		"auditor":                       {meetings.Actor{Membership: actorMembership, OrganizationAuditor: true}, false},
		"admin without assignment":      {meetings.Actor{Membership: actorMembership}, false},
		"person without a Membership":   {meetings.Actor{}, false},
		"manager of another department": {actorOnlyIn(otherDepartment, directory.RoleDepartmentManager), false},
	}
	for name, c := range cases {
		request := meetings.AccessRequest{Action: meetings.ActionCreate, Department: ownDepartment}
		if got := meetings.Allows(c.actor, request); got != c.want {
			t.Errorf("%s: allowed = %v, want %v", name, got, c.want)
		}
	}
}

func TestComponentTheOrganizerTheDepartmentAndTheAuditorMayRead(t *testing.T) {
	cases := map[string]struct {
		actor meetings.Actor
		want  bool
	}{
		"organizer who left the department": {meetings.Actor{Membership: someoneElse}, true},
		"department manager":                {actorIn(directory.RoleDepartmentManager), true},
		"collaborator":                      {actorIn(directory.RoleCollaborator), true},
		"department reader":                 {actorIn(directory.RoleDepartmentReader), true},
		"auditor":                           {meetings.Actor{Membership: actorMembership, OrganizationAuditor: true}, true},
		"admin without assignment":          {meetings.Actor{Membership: actorMembership}, false},
		"person without a Membership":       {meetings.Actor{}, false},
		"another department":                {actorOnlyIn(otherDepartment, directory.RoleDepartmentManager), false},
	}
	for name, c := range cases {
		request := meetings.AccessRequest{Action: meetings.ActionRead, Department: ownDepartment, Organizer: someoneElse}
		if got := meetings.Allows(c.actor, request); got != c.want {
			t.Errorf("%s: allowed = %v, want %v", name, got, c.want)
		}
	}
}

func TestComponentAnUnknownActionIsDenied(t *testing.T) {
	actor := actorIn(directory.RoleDepartmentManager)
	actor.OrganizationAuditor = true

	request := meetings.AccessRequest{Action: "delete", Department: ownDepartment, Organizer: actorMembership}

	if meetings.Allows(actor, request) {
		t.Fatal("an action the policy does not know must be denied")
	}
}

func organizerIn2(role directory.Role) meetings.Actor {
	return meetings.Actor{
		Membership:  someoneElse,
		Departments: map[organizations.DepartmentID]directory.Role{ownDepartment: role},
	}
}

func TestComponentOnlyTheOrganizerStillPlacedAndTheDepartmentManagersMayChangeAMeeting(t *testing.T) {
	cases := map[string]struct {
		actor meetings.Actor
		want  bool
	}{
		"organizer who is a collaborator":   {organizerIn2(directory.RoleCollaborator), true},
		"organizer who is a manager":        {organizerIn2(directory.RoleDepartmentManager), true},
		"organizer who only reads":          {organizerIn2(directory.RoleDepartmentReader), false},
		"organizer who left the department": {meetings.Actor{Membership: someoneElse}, false},
		"organizer placed elsewhere":        {meetings.Actor{Membership: someoneElse, Departments: map[organizations.DepartmentID]directory.Role{otherDepartment: directory.RoleDepartmentManager}}, false},
		"department manager":                {actorIn(directory.RoleDepartmentManager), true},
		"collaborator":                      {actorIn(directory.RoleCollaborator), false},
		"department reader":                 {actorIn(directory.RoleDepartmentReader), false},
		"auditor":                           {meetings.Actor{Membership: actorMembership, OrganizationAuditor: true}, false},
		"admin without assignment":          {meetings.Actor{Membership: actorMembership}, false},
		"person without a Membership":       {meetings.Actor{}, false},
		"manager of another department":     {actorOnlyIn(otherDepartment, directory.RoleDepartmentManager), false},
	}
	actions := []meetings.Action{
		meetings.ActionEdit, meetings.ActionCancel, meetings.ActionAddParticipant, meetings.ActionRemoveParticipant,
		meetings.ActionFinish,
	}
	for _, action := range actions {
		for name, c := range cases {
			request := meetings.AccessRequest{Action: action, Department: ownDepartment, Organizer: someoneElse}
			if got := meetings.Allows(c.actor, request); got != c.want {
				t.Errorf("%s %s: allowed = %v, want %v", action, name, got, c.want)
			}
		}
	}
}

func TestComponentOnlyTheOrganizerStillPlacedMayStart(t *testing.T) {
	cases := map[string]struct {
		actor meetings.Actor
		want  bool
	}{
		"organizer who is a collaborator":   {organizerIn2(directory.RoleCollaborator), true},
		"organizer who is a manager":        {organizerIn2(directory.RoleDepartmentManager), true},
		"organizer who only reads":          {organizerIn2(directory.RoleDepartmentReader), false},
		"organizer who left the department": {meetings.Actor{Membership: someoneElse}, false},
		"another department manager":        {actorIn(directory.RoleDepartmentManager), false},
	}
	for _, action := range []meetings.Action{meetings.ActionStart, meetings.ActionDiscardAudio} {
		for name, c := range cases {
			request := meetings.AccessRequest{Action: action, Department: ownDepartment, Organizer: someoneElse}
			if got := meetings.Allows(c.actor, request); got != c.want {
				t.Errorf("%s %s: allowed = %v, want %v", action, name, got, c.want)
			}
		}
	}
}

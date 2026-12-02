package httpapi

import (
	"context"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routeListPeople = "GET /organizations/{organization}/departments/{department}/assignments"
	routeAssign     = "PUT /organizations/{organization}/departments/{department}/assignments/{membership}"
	routeUnassign   = "DELETE /organizations/{organization}/departments/{department}/assignments/{membership}"
	routeOwnProfile = "GET /organizations/{organization}/profile"
	pathMembership  = "membership"
)

// DepartmentPeopleManager manages who works in each Department and shows a User their own profile.
type DepartmentPeopleManager interface {
	DepartmentPeople(ctx context.Context, member organizations.Member, id organizations.ID, department string) ([]directory.Person, error)
	Assign(ctx context.Context, member organizations.Member, id organizations.ID, target directory.AssignmentTarget, role string) (directory.Assignment, error)
	Unassign(ctx context.Context, member organizations.Member, id organizations.ID, target directory.AssignmentTarget) error
	OwnProfile(ctx context.Context, member organizations.Member, id organizations.ID) (directory.Profile, error)
}

type assignRequest struct {
	Role string `json:"role"`
}

type assignmentResponse struct {
	MembershipID string `json:"membership_id"`
	DepartmentID string `json:"department_id"`
	Role         string `json:"role"`
}

type personResponse struct {
	MembershipID string `json:"membership_id"`
	Name         string `json:"name"`
	JobTitle     string `json:"job_title"`
	Role         string `json:"role"`
}

type peopleResponse struct {
	People []personResponse `json:"people"`
}

// WithDepartmentPeople adds the routes that place people in Departments and show a User's profile.
func WithDepartmentPeople(manager DepartmentPeopleManager) Option {
	return func(a *api, mux *http.ServeMux) {
		a.people = manager
		mux.HandleFunc(routeListPeople, a.listPeople)
		mux.HandleFunc(routeAssign, a.assign)
		mux.HandleFunc(routeUnassign, a.unassign)
		mux.HandleFunc(routeOwnProfile, a.ownProfile)
	}
}

func assignmentTargetOf(r *http.Request) directory.AssignmentTarget {
	return directory.AssignmentTarget{Department: r.PathValue(pathDepartment), Membership: r.PathValue(pathMembership)}
}

func (a *api) listPeople(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	people, err := a.people.DepartmentPeople(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathDepartment))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	response := peopleResponse{People: make([]personResponse, 0, len(people))}
	for _, p := range people {
		response.People = append(response.People, personResponse{
			MembershipID: string(p.Membership), Name: p.Name, JobTitle: p.JobTitle, Role: string(p.Role),
		})
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *api) assign(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request assignRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	assignment, err := a.people.Assign(r.Context(), memberOf(session), pathOrganizationID(r), assignmentTargetOf(r), request.Role)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, assignmentResponse{
		MembershipID: string(assignment.Membership), DepartmentID: string(assignment.Department), Role: string(assignment.Role),
	})
}

func (a *api) unassign(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	if err := a.people.Unassign(r.Context(), memberOf(session), pathOrganizationID(r), assignmentTargetOf(r)); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

package httpapi

import (
	"context"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routeChangeSettings   = "PUT /organizations/{organization}"
	routeListDepartments  = "GET /organizations/{organization}/departments"
	routeCreateDepartment = "POST /organizations/{organization}/departments"
	routeChangeDepartment = "PUT /organizations/{organization}/departments/{department}"
	routeDepartmentStatus = "PUT /organizations/{organization}/departments/{department}/status"
	pathDepartment        = "department"
)

// OrganizationAdministrator runs the operations of Organization Admins on their active Organization.
type OrganizationAdministrator interface {
	ChangeSettings(
		ctx context.Context, member organizations.Member, id organizations.ID, input organizations.Settings,
	) (organizations.Organization, error)
	CreateDepartment(
		ctx context.Context, member organizations.Member, id organizations.ID, input organizations.DepartmentInput,
	) (organizations.Department, error)
	ChangeDepartment(
		ctx context.Context, member organizations.Member, id organizations.ID, department string,
		input organizations.DepartmentInput,
	) (organizations.Department, error)
	Departments(ctx context.Context, member organizations.Member, id organizations.ID) ([]organizations.Department, error)
	ChangeDepartmentStatus(
		ctx context.Context, member organizations.Member, id organizations.ID, department, status string,
	) (organizations.DepartmentStatus, error)
}

type settingsRequest struct {
	Name     string `json:"name"`
	TimeZone string `json:"time_zone"`
}

// WithOrganizationAdministration adds the routes that change the active Organization's settings
// and manage its Departments.
func WithOrganizationAdministration(administrator OrganizationAdministrator) Option {
	return func(a *api, mux *http.ServeMux) {
		a.administrator = administrator
		mux.HandleFunc(routeChangeSettings, a.changeSettings)
		mux.HandleFunc(routeListDepartments, a.listDepartments)
		mux.HandleFunc(routeCreateDepartment, a.createDepartment)
		mux.HandleFunc(routeChangeDepartment, a.changeDepartment)
		mux.HandleFunc(routeDepartmentStatus, a.changeDepartmentStatus)
	}
}

func memberOf(session identity.CurrentSession) organizations.Member {
	return organizations.Member{
		User: session.UserID, Organization: organizations.ID(session.ActiveOrganization),
		SecondFactorAt: session.SecondFactorAt, At: session.CheckedAt,
	}
}

func pathOrganizationID(r *http.Request) organizations.ID {
	return organizations.ID(r.PathValue(pathOrganization))
}

func (a *api) changeSettings(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request settingsRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	changed, err := a.administrator.ChangeSettings(r.Context(), memberOf(session), pathOrganizationID(r),
		organizations.Settings{Name: request.Name, TimeZone: request.TimeZone})
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toOrganizationResponse(changed))
}

func (a *api) changeDepartmentStatus(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request membershipStatusRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	department := r.PathValue(pathDepartment)
	status, err := a.administrator.ChangeDepartmentStatus(r.Context(), memberOf(session), pathOrganizationID(r), department, request.Status)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, departmentResponse{ID: department, Status: string(status)})
}

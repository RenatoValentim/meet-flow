package httpapi

import (
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

type departmentRequest struct {
	Name string `json:"name"`
	Code string `json:"code"`
}

type departmentResponse struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Code   string `json:"code,omitempty"`
	Status string `json:"status,omitempty"`
}

type departmentsResponse struct {
	Departments []departmentResponse `json:"departments"`
}

func toDepartmentResponse(department organizations.Department) departmentResponse {
	return departmentResponse{
		ID: string(department.ID), Name: department.Name, Code: department.Code, Status: string(department.Status),
	}
}

func (a *api) listDepartments(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	departments, err := a.administrator.Departments(r.Context(), memberOf(session), pathOrganizationID(r))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	response := departmentsResponse{Departments: make([]departmentResponse, 0, len(departments))}
	for _, department := range departments {
		response.Departments = append(response.Departments, toDepartmentResponse(department))
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *api) createDepartment(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request departmentRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	created, err := a.administrator.CreateDepartment(r.Context(), memberOf(session), pathOrganizationID(r),
		organizations.DepartmentInput{Name: request.Name, Code: request.Code})
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toDepartmentResponse(created))
}

func (a *api) changeDepartment(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request departmentRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	changed, err := a.administrator.ChangeDepartment(r.Context(), memberOf(session), pathOrganizationID(r),
		r.PathValue(pathDepartment), organizations.DepartmentInput{Name: request.Name, Code: request.Code})
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toDepartmentResponse(changed))
}

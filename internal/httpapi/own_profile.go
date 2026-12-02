package httpapi

import "net/http"

type profileDepartmentResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type profileResponse struct {
	Name        string                      `json:"name"`
	JobTitle    string                      `json:"job_title"`
	Departments []profileDepartmentResponse `json:"departments"`
}

func (a *api) ownProfile(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	profile, err := a.people.OwnProfile(r.Context(), memberOf(session), pathOrganizationID(r))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	response := profileResponse{Name: profile.Name, JobTitle: profile.JobTitle,
		Departments: make([]profileDepartmentResponse, 0, len(profile.Departments))}
	for _, department := range profile.Departments {
		response.Departments = append(response.Departments, profileDepartmentResponse{
			ID: string(department.ID), Name: department.Name, Role: string(department.Role),
		})
	}
	writeJSON(w, http.StatusOK, response)
}

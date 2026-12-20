package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routeChooseOrganization = "PUT /session/active-organization"
	routeReadOrganization   = "GET /organizations/{organization}"
)

// OrganizationChooser lists and chooses the Organizations a User works in.
type OrganizationChooser interface {
	ChooseOrganization(ctx context.Context, token, organization string) (identity.CurrentSession, error)
	UsableOrganizations(ctx context.Context, session identity.CurrentSession) ([]identity.OrganizationChoice, error)
}

// OrganizationViewer reads the active Organization.
type OrganizationViewer interface {
	Find(ctx context.Context, active, id organizations.ID) (organizations.Organization, error)
}

type chooseOrganizationRequest struct {
	OrganizationID string `json:"organization_id"`
}

type organizationChoiceResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type memberSessionResponse struct {
	ExpiresAt            time.Time                    `json:"expires_at"`
	ActiveOrganizationID string                       `json:"active_organization_id,omitempty"`
	Organizations        []organizationChoiceResponse `json:"organizations"`
}

// WithOrganizationAccess adds the routes that choose and read the active Organization, and lists
// the usable Organizations in the session.
func WithOrganizationAccess(chooser OrganizationChooser, viewer OrganizationViewer) Option {
	return func(a *api, mux *http.ServeMux) {
		a.chooser, a.viewer = chooser, viewer
		mux.HandleFunc(routeReadSession, a.readMemberSession)
		mux.HandleFunc(routeChooseOrganization, a.chooseOrganization)
		mux.HandleFunc(routeReadOrganization, a.readOrganization)
	}
}

func (a *api) readMemberSession(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	a.writeMemberSession(w, r, session)
}

func (a *api) chooseOrganization(w http.ResponseWriter, r *http.Request) {
	token, ok := sessionToken(r)
	if !ok {
		a.writeFailure(w, r, identity.ErrUnauthenticated)
		return
	}
	var request chooseOrganizationRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	session, err := a.chooser.ChooseOrganization(r.Context(), token, request.OrganizationID)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	a.writeMemberSession(w, r, session)
}

func (a *api) writeMemberSession(w http.ResponseWriter, r *http.Request, session identity.CurrentSession) {
	choices, err := a.chooser.UsableOrganizations(r.Context(), session)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	response := memberSessionResponse{
		ExpiresAt:            session.ExpiresAt,
		ActiveOrganizationID: string(session.ActiveOrganization),
		Organizations:        make([]organizationChoiceResponse, 0, len(choices)),
	}
	for _, choice := range choices {
		response.Organizations = append(response.Organizations, organizationChoiceResponse{ID: string(choice.ID), Name: choice.Name})
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *api) readOrganization(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	organization, err := a.viewer.Find(r.Context(), organizations.ID(session.ActiveOrganization),
		organizations.ID(r.PathValue(pathOrganization)))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toOrganizationResponse(organization))
}

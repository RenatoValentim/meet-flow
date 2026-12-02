package httpapi

import (
	"context"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routeOrganizationRole   = "PUT /organizations/{organization}/memberships/{membership}/organization-role"
	routeOrganizationAudits = "GET /organizations/{organization}/audit-records"
)

// OrganizationRoleManager grants Organization roles and reads an Organization's Audit Records.
type OrganizationRoleManager interface {
	ChangeOrganizationRole(ctx context.Context, member organizations.Member, id organizations.ID, membership, role string) (directory.Role, error)
	AuditRecords(ctx context.Context, member organizations.Member, id organizations.ID) ([]audit.Record, error)
}

type organizationRoleResponse struct {
	MembershipID string `json:"membership_id"`
	Role         string `json:"role"`
}

// WithOrganizationRoles adds the routes that grant Organization roles and read Audit Records.
func WithOrganizationRoles(manager OrganizationRoleManager) Option {
	return func(a *api, mux *http.ServeMux) {
		a.roles = manager
		mux.HandleFunc(routeOrganizationRole, a.changeOrganizationRole)
		mux.HandleFunc(routeOrganizationAudits, a.organizationAuditRecords)
	}
}

func (a *api) changeOrganizationRole(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request assignRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	membership := r.PathValue(pathMembership)
	role, err := a.roles.ChangeOrganizationRole(r.Context(), memberOf(session), pathOrganizationID(r), membership, request.Role)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, organizationRoleResponse{MembershipID: membership, Role: string(role)})
}

func (a *api) organizationAuditRecords(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	records, err := a.roles.AuditRecords(r.Context(), memberOf(session), pathOrganizationID(r))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAuditRecordsResponse(records))
}

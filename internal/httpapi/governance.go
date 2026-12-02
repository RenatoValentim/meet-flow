package httpapi

import (
	"context"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routeLeaveAdmin         = "POST /organizations/{organization}/admin-departure"
	routeRequestAppointment = "POST /organizations/{organization}/admin-appointments"
	routeViewAppointment    = "GET /admin-appointments/{token}"
	routeConfirmAppointment = "POST /admin-appointments/{token}/confirmation"
	routeChangeContact      = "PUT /organizations/{organization}/contact"
)

// GovernanceManager handles who administers an Organization and who confirms new Organization Admins.
type GovernanceManager interface {
	LeaveAdmin(ctx context.Context, member organizations.Member, id organizations.ID, successor string) error
	RequestAppointment(ctx context.Context, actor identity.UserID, id organizations.ID, email string) error
	ViewAppointment(ctx context.Context, token string) (directory.AppointmentView, error)
	ConfirmAppointment(ctx context.Context, token string) error
	ChangeContact(ctx context.Context, actor identity.UserID, id organizations.ID, email string) error
}

type departureRequest struct {
	SuccessorMembershipID string `json:"successor_membership_id"`
}

type appointmentViewResponse struct {
	Organization string `json:"organization"`
	Email        string `json:"email"`
}

// WithGovernance adds the routes for admin departure, admin appointment, and Organization Contact
// changes.
func WithGovernance(manager GovernanceManager) Option {
	return func(a *api, mux *http.ServeMux) {
		a.governance = manager
		mux.HandleFunc(routeLeaveAdmin, a.leaveAdmin)
		mux.HandleFunc(routeRequestAppointment, a.requestAppointment)
		mux.HandleFunc(routeViewAppointment, a.viewAppointment)
		mux.HandleFunc(routeConfirmAppointment, a.confirmAppointment)
		mux.HandleFunc(routeChangeContact, a.changeContact)
	}
}

func (a *api) leaveAdmin(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request departureRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	if err := a.governance.LeaveAdmin(r.Context(), memberOf(session), pathOrganizationID(r), request.SuccessorMembershipID); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) requestAppointment(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request inviteRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	if err := a.governance.RequestAppointment(r.Context(), session.UserID, pathOrganizationID(r), request.Email); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (a *api) viewAppointment(w http.ResponseWriter, r *http.Request) {
	view, err := a.governance.ViewAppointment(r.Context(), r.PathValue(pathToken))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, appointmentViewResponse{Organization: view.Organization, Email: string(view.Email)})
}

func (a *api) confirmAppointment(w http.ResponseWriter, r *http.Request) {
	if err := a.governance.ConfirmAppointment(r.Context(), r.PathValue(pathToken)); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) changeContact(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request inviteRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	if err := a.governance.ChangeContact(r.Context(), session.UserID, pathOrganizationID(r), request.Email); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

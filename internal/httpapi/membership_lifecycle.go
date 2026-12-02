package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routeMembershipStatus  = "PUT /organizations/{organization}/memberships/{membership}/status"
	routeMembershipEndDate = "PUT /organizations/{organization}/memberships/{membership}/end-date"
)

// MembershipLifecycleManager suspends, reactivates, and ends Memberships.
type MembershipLifecycleManager interface {
	ChangeMembershipStatus(ctx context.Context, member organizations.Member, id organizations.ID, membership, status string) (directory.MembershipStatus, error)
	SetMembershipEndDate(ctx context.Context, member organizations.Member, id organizations.ID, membership string, endsAt *time.Time) error
}

type membershipStatusRequest struct {
	Status string `json:"status"`
}

type membershipStatusResponse struct {
	MembershipID string `json:"membership_id"`
	Status       string `json:"status"`
}

type endDateRequest struct {
	EndsAt *time.Time `json:"ends_at"`
}

type endDateResponse struct {
	MembershipID string     `json:"membership_id"`
	EndsAt       *time.Time `json:"ends_at"`
}

// WithMembershipLifecycle adds the routes that change a Membership's status and end date.
func WithMembershipLifecycle(manager MembershipLifecycleManager) Option {
	return func(a *api, mux *http.ServeMux) {
		a.lifecycle = manager
		mux.HandleFunc(routeMembershipStatus, a.changeMembershipStatus)
		mux.HandleFunc(routeMembershipEndDate, a.setMembershipEndDate)
	}
}

func (a *api) changeMembershipStatus(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request membershipStatusRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	membership := r.PathValue(pathMembership)
	status, err := a.lifecycle.ChangeMembershipStatus(r.Context(), memberOf(session), pathOrganizationID(r), membership, request.Status)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, membershipStatusResponse{MembershipID: membership, Status: string(status)})
}

func (a *api) setMembershipEndDate(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request endDateRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	membership := r.PathValue(pathMembership)
	if err := a.lifecycle.SetMembershipEndDate(r.Context(), memberOf(session), pathOrganizationID(r), membership, request.EndsAt); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, endDateResponse{MembershipID: membership, EndsAt: request.EndsAt})
}

package httpapi

import (
	"context"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routeInviteMember = "POST /organizations/{organization}/invitations"
	routeRevokeMember = "DELETE /organizations/{organization}/invitations/{invitation}"
	pathInvitation    = "invitation"
)

// MemberInviter invites people to the Departments of the active Organization and revokes those
// Invitations.
type MemberInviter interface {
	InviteMember(
		ctx context.Context, member organizations.Member, id organizations.ID, input directory.MemberInvitationInput,
	) (directory.InvitationSent, error)
	RevokeMemberInvitation(ctx context.Context, member organizations.Member, id organizations.ID, invitation string) error
}

type memberInvitationRequest struct {
	Email        string `json:"email"`
	DepartmentID string `json:"department_id"`
	Role         string `json:"role"`
}

// WithMemberInvitations adds the routes that invite people to Departments and revoke Invitations.
func WithMemberInvitations(inviter MemberInviter) Option {
	return func(a *api, mux *http.ServeMux) {
		a.members = inviter
		mux.HandleFunc(routeInviteMember, a.inviteMember)
		mux.HandleFunc(routeRevokeMember, a.revokeMemberInvitation)
	}
}

func (a *api) inviteMember(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request memberInvitationRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	sent, err := a.members.InviteMember(r.Context(), memberOf(session), pathOrganizationID(r), directory.MemberInvitationInput{
		Email: request.Email, Department: request.DepartmentID, Role: request.Role,
	})
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, invitationSentResponse{InvitationID: string(sent.ID), ExpiresAt: sent.ExpiresAt})
}

func (a *api) revokeMemberInvitation(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	err := a.members.RevokeMemberInvitation(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathInvitation))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

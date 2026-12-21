package httpapi

import (
	"context"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routeInviteFirstAdmin = "POST /organizations/{organization}/first-admin-invitation"
	routeViewInvitation   = "GET /invitations/{token}"
	routeSendEmailCode    = "POST /invitations/{token}/email-code"
	routeConfirmEmailCode = "POST /invitations/{token}/email-code/confirmation"
	routeSetUpAccount     = "POST /invitations/{token}/account"
	routeAcceptInvitation = "POST /invitations/{token}/acceptance"
	routeAcceptWithLogin  = "POST /invitations/{token}/membership"

	pathOrganization = "organization"
	pathToken        = "token"
)

// FirstAdminInviter invites the first Organization Admin of a Pending Organization.
type FirstAdminInviter interface {
	InviteFirstAdmin(
		ctx context.Context, actor identity.UserID, organization organizations.ID, email string,
	) (directory.InvitationSent, error)
}

// InvitationJourney runs the steps an invited person takes, each identified by the client address. Accept
// returns the session the person starts by accepting.
type InvitationJourney interface {
	ViewInvitation(ctx context.Context, client, token string) (directory.InvitationView, error)
	SendEmailCode(ctx context.Context, client, token string) error
	ConfirmEmailCode(ctx context.Context, client, token, code string) (identity.Token, error)
	SetUpAccount(ctx context.Context, client, token, proof string, input directory.AccountInput) (string, error)
	Accept(ctx context.Context, client, token, proof, code string) (identity.IssuedToken, error)
}

// LoginJourney runs the steps of an invited person who already has a login.
type LoginJourney interface {
	InvitedEmailHasLogin(ctx context.Context, client, token string) (bool, error)
	AcceptWithLogin(ctx context.Context, client, token, proof string, input directory.LoginAcceptanceInput) error
}

// WithInvitations adds the Invitation routes to the handler.
func WithInvitations(inviter FirstAdminInviter, journey InvitationJourney, logins LoginJourney) Option {
	return func(a *api, mux *http.ServeMux) {
		a.inviter, a.journey, a.logins = inviter, journey, logins
		mux.HandleFunc(routeInviteFirstAdmin, a.inviteFirstAdmin)
		mux.HandleFunc(routeViewInvitation, a.viewInvitation)
		mux.HandleFunc(routeSendEmailCode, a.sendEmailCode)
		mux.HandleFunc(routeConfirmEmailCode, a.confirmEmailCode)
		mux.HandleFunc(routeSetUpAccount, a.setUpAccount)
		mux.HandleFunc(routeAcceptInvitation, a.acceptInvitation)
		mux.HandleFunc(routeAcceptWithLogin, a.acceptWithLogin)
	}
}

func (a *api) inviteFirstAdmin(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request inviteRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	organization := organizations.ID(r.PathValue(pathOrganization))
	sent, err := a.inviter.InviteFirstAdmin(r.Context(), session.UserID, organization, request.Email)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, invitationSentResponse{InvitationID: string(sent.ID), ExpiresAt: sent.ExpiresAt})
}

func (a *api) viewInvitation(w http.ResponseWriter, r *http.Request) {
	view, err := a.journey.ViewInvitation(r.Context(), clientOf(r), r.PathValue(pathToken))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, invitationViewResponse{
		OrganizationName: view.OrganizationName, DepartmentName: view.DepartmentName, Role: string(view.Role),
		InvitedBy: string(view.InvitedBy), ExpiresAt: view.ExpiresAt,
	})
}

func (a *api) sendEmailCode(w http.ResponseWriter, r *http.Request) {
	if err := a.journey.SendEmailCode(r.Context(), clientOf(r), r.PathValue(pathToken)); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) confirmEmailCode(w http.ResponseWriter, r *http.Request) {
	var request confirmCodeRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	proof, err := a.journey.ConfirmEmailCode(r.Context(), clientOf(r), r.PathValue(pathToken), request.Code)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	hasLogin, err := a.logins.InvitedEmailHasLogin(r.Context(), clientOf(r), r.PathValue(pathToken))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, proofResponse{ProofToken: string(proof), HasLogin: hasLogin})
}

func (a *api) setUpAccount(w http.ResponseWriter, r *http.Request) {
	var request accountRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	proof, _ := bearerToken(r)
	input := directory.AccountInput{
		Name: request.Name, JobTitle: request.JobTitle, Password: request.Password, SecondFactor: request.SecondFactor,
	}
	uri, err := a.journey.SetUpAccount(r.Context(), clientOf(r), r.PathValue(pathToken), proof, input)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	response := authenticatorResponse{SecondFactor: string(identity.SecondFactorAuthenticatorApp), AuthenticatorURI: uri}
	if uri == "" {
		response.SecondFactor = string(identity.SecondFactorEmailCode)
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *api) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var request acceptRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	proof, _ := bearerToken(r)
	session, err := a.journey.Accept(r.Context(), clientOf(r), r.PathValue(pathToken), proof, request.Code)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	setSessionCookie(w, string(session.Token), session.ExpiresAt)
	writeJSON(w, http.StatusCreated, tokenResponse{
		SessionToken: string(session.Token), ExpiresAt: session.ExpiresAt, ActiveOrganizationID: string(session.ActiveOrganization),
	})
}

func (a *api) acceptWithLogin(w http.ResponseWriter, r *http.Request) {
	var request loginAcceptanceRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	proof, _ := bearerToken(r)
	input := directory.LoginAcceptanceInput{
		Name: request.Name, JobTitle: request.JobTitle, Password: request.Password, Code: request.Code,
	}
	if err := a.logins.AcceptWithLogin(r.Context(), clientOf(r), r.PathValue(pathToken), proof, input); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

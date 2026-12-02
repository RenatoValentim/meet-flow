package httpapi

import (
	"context"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	routeInvitePlatformAdmin = "POST /platform/admins"
	routeListPlatformAdmins  = "GET /platform/admins"
	routeAuthorizeRecovery   = "POST /platform/admins/{user}/recovery-authorization"
	routeSetUpPlatformAdmin  = "POST /platform-admin-invitations/{token}/account"
	routeAcceptPlatformAdmin = "POST /platform-admin-invitations/{token}/acceptance"
	pathUser                 = "user"
)

// PlatformAdminManager creates Platform Admins and authorizes each other's recovery.
type PlatformAdminManager interface {
	InvitePlatformAdmin(ctx context.Context, session identity.CurrentSession, email string) error
	PlatformAdmins(ctx context.Context, session identity.CurrentSession) ([]identity.PlatformAdminSummary, error)
	AuthorizePlatformRecovery(ctx context.Context, session identity.CurrentSession, target string) error
	SetUpPlatformAdmin(ctx context.Context, token, password string) (string, error)
	AcceptPlatformAdmin(ctx context.Context, token, code string) error
}

type platformAccountRequest struct {
	Password string `json:"password"`
}

type platformAdminResponse struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
}

type platformAdminsResponse struct {
	PlatformAdmins []platformAdminResponse `json:"platform_admins"`
}

// WithPlatformAdmins adds the routes that manage Platform Admins.
func WithPlatformAdmins(manager PlatformAdminManager) Option {
	return func(a *api, mux *http.ServeMux) {
		a.platform = manager
		mux.HandleFunc(routeInvitePlatformAdmin, a.invitePlatformAdmin)
		mux.HandleFunc(routeListPlatformAdmins, a.listPlatformAdmins)
		mux.HandleFunc(routeAuthorizeRecovery, a.authorizeRecovery)
		mux.HandleFunc(routeSetUpPlatformAdmin, a.setUpPlatformAdmin)
		mux.HandleFunc(routeAcceptPlatformAdmin, a.acceptPlatformAdmin)
	}
}

func (a *api) invitePlatformAdmin(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request inviteRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	if err := a.platform.InvitePlatformAdmin(r.Context(), session, request.Email); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (a *api) listPlatformAdmins(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	admins, err := a.platform.PlatformAdmins(r.Context(), session)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	response := platformAdminsResponse{PlatformAdmins: make([]platformAdminResponse, 0, len(admins))}
	for _, admin := range admins {
		response.PlatformAdmins = append(response.PlatformAdmins, platformAdminResponse{UserID: string(admin.UserID), Email: string(admin.Email)})
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *api) authorizeRecovery(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	if err := a.platform.AuthorizePlatformRecovery(r.Context(), session, r.PathValue(pathUser)); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) setUpPlatformAdmin(w http.ResponseWriter, r *http.Request) {
	var request platformAccountRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	uri, err := a.platform.SetUpPlatformAdmin(r.Context(), r.PathValue(pathToken), request.Password)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, authenticatorResponse{SecondFactor: string(identity.SecondFactorAuthenticatorApp), AuthenticatorURI: uri})
}

func (a *api) acceptPlatformAdmin(w http.ResponseWriter, r *http.Request) {
	var request acceptRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	if err := a.platform.AcceptPlatformAdmin(r.Context(), r.PathValue(pathToken), request.Code); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

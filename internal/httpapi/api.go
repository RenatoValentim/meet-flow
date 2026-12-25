// Package httpapi exposes the application's capabilities over HTTP with JSON.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	routeLogin        = "POST /login"
	routeSecondFactor = "POST /login/second-factor"
	routeReadSession  = "GET /session"
	routeEndSession   = "DELETE /session"

	routeCreateOrganization  = "POST /organizations"
	routePlatformAuditRecord = "GET /platform/audit-records"
	routeOrganizationStatus  = "PUT /organizations/{organization}/status"
)

// Authenticator runs login and session operations.
type Authenticator interface {
	BeginLogin(ctx context.Context, email, password string) (identity.IssuedToken, error)
	CompleteLogin(ctx context.Context, attemptToken, code string) (identity.IssuedToken, error)
	Authenticate(ctx context.Context, token string) (identity.CurrentSession, error)
	EndSession(ctx context.Context, token string) error
}

type api struct {
	authenticator Authenticator
	organizations OrganizationManager
	inviter       FirstAdminInviter
	journey       InvitationJourney
	logins        LoginJourney
	chooser       OrganizationChooser
	viewer        OrganizationViewer
	administrator OrganizationAdministrator
	members       MemberInviter
	people        DepartmentPeopleManager
	roles         OrganizationRoleManager
	enroller      AuthenticatorEnroller
	lifecycle     MembershipLifecycleManager
	recoverer     PasswordRecoverer
	replacer      LostFactorReplacer
	canceller     HoldCanceller
	governance    GovernanceManager
	platform      PlatformAdminManager
	blocker       UserBlocker
	meetings      MeetingManager
	participants  MeetingParticipants
	notices       NoticeManager
	recorder      MeetingRecorder
	audio         AudioReceiver
	listener      AudioListener
	finisher      RecordingFinisher
	discarder     AudioDiscarder
	transcripts   TranscriptReader
	trustedProxy  string
	publicOrigin  string
	logger        *slog.Logger
}

// Option adds optional routes to the handler.
type Option func(a *api, mux *http.ServeMux)

// NewHandler returns the HTTP handler of the API. It logs one identifier-only line per request.
func NewHandler(authenticator Authenticator, organizations OrganizationManager, logger *slog.Logger, options ...Option) http.Handler {
	a := &api{authenticator: authenticator, organizations: organizations, logger: logger}

	mux := http.NewServeMux()
	mux.HandleFunc(routeLogin, a.beginLogin)
	mux.HandleFunc(routeSecondFactor, a.completeLogin)
	mux.HandleFunc(routeEndSession, a.endSession)
	mux.HandleFunc(routeCreateOrganization, a.createOrganization)
	mux.HandleFunc(routePlatformAuditRecord, a.platformAuditRecords)
	mux.HandleFunc(routeOrganizationStatus, a.changeOrganizationStatus)
	for _, option := range options {
		option(a, mux)
	}
	if a.chooser == nil {
		mux.HandleFunc(routeReadSession, a.readSession)
	}
	return a.observe(mux)
}

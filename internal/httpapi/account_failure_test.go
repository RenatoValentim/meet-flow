package httpapi_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/httpapi"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

type failingAccounts struct{ err error }

func (f failingAccounts) RequestRecovery(context.Context, string) error { return f.err }

func (f failingAccounts) ViewRecovery(context.Context, string) (identity.Recovery, identity.SecondFactor, error) {
	return identity.Recovery{}, "", f.err
}

func (f failingAccounts) CompleteRecovery(context.Context, string, string, string) error {
	return f.err
}

func (f failingAccounts) StartAuthenticatorEnrolment(context.Context, identity.CurrentSession) (string, error) {
	return "", f.err
}

func (f failingAccounts) ConfirmAuthenticatorEnrolment(context.Context, identity.CurrentSession, string) error {
	return f.err
}

func (f failingAccounts) ChangeMembershipStatus(
	context.Context, organizations.Member, organizations.ID, string, string,
) (directory.MembershipStatus, error) {
	return "", f.err
}

func (f failingAccounts) SetMembershipEndDate(context.Context, organizations.Member, organizations.ID, string, *time.Time) error {
	return f.err
}

func (f failingAccounts) ReplaceLostFactor(context.Context, string, string, string) (string, error) {
	return "otpauth://totp/meet-flow:a?secret=ABC", f.err
}

func (f failingAccounts) ConfirmLostFactor(context.Context, string, string) error { return f.err }

func (f failingAccounts) ViewHold(context.Context, string) (time.Time, error) {
	return time.Time{}, f.err
}

func (f failingAccounts) CancelHold(context.Context, string) error { return f.err }

func (f failingAccounts) LeaveAdmin(context.Context, organizations.Member, organizations.ID, string) error {
	return f.err
}

func (f failingAccounts) RequestAppointment(context.Context, identity.UserID, organizations.ID, string) error {
	return f.err
}

func (f failingAccounts) ViewAppointment(context.Context, string) (directory.AppointmentView, error) {
	return directory.AppointmentView{}, f.err
}

func (f failingAccounts) ConfirmAppointment(context.Context, string) error { return f.err }

func (f failingAccounts) ChangeContact(context.Context, identity.UserID, organizations.ID, string) error {
	return f.err
}

func (f failingAccounts) InvitePlatformAdmin(context.Context, identity.CurrentSession, string) error {
	return f.err
}

func (f failingAccounts) PlatformAdmins(context.Context, identity.CurrentSession) ([]identity.PlatformAdminSummary, error) {
	return []identity.PlatformAdminSummary{{UserID: "u", Email: "a@example.com"}}, f.err
}

func (f failingAccounts) AuthorizePlatformRecovery(context.Context, identity.CurrentSession, string) error {
	return f.err
}

func (f failingAccounts) SetUpPlatformAdmin(context.Context, string, string) (string, error) {
	return "otpauth://totp/meet-flow:a?secret=ABC", f.err
}

func (f failingAccounts) AcceptPlatformAdmin(context.Context, string, string) error { return f.err }

func (f failingAccounts) SetBlock(context.Context, identity.CurrentSession, string, bool) error {
	return f.err
}

func accountHandler(err error) http.Handler {
	fake := failingAccounts{err: err}
	return httpapi.NewHandler(sessionAuthenticator{}, failingOrganizations{}, slog.New(slog.DiscardHandler),
		httpapi.WithPasswordRecovery(fake), httpapi.WithAuthenticatorEnrolment(fake), httpapi.WithMembershipLifecycle(fake),
		httpapi.WithLostFactorRecovery(fake, fake), httpapi.WithGovernance(fake),
		httpapi.WithPlatformAdmins(fake), httpapi.WithUserBlocks(fake))
}

func TestFunctionalAccountFailuresExplainTheNextStep(t *testing.T) {
	cases := map[error]struct {
		status int
		code   string
	}{
		identity.ErrRecoveryUnavailable:              {http.StatusGone, "recovery_unavailable"},
		identity.ErrRecentSecondFactorRequired:       {http.StatusForbidden, "recent_second_factor_required"},
		identity.ErrNoPendingAuthenticator:           {http.StatusConflict, "no_pending_authenticator"},
		organizations.ErrAuthenticatorRequired:       {http.StatusForbidden, "authenticator_required"},
		directory.ErrInvalidOrganizationRole:         {http.StatusBadRequest, "invalid_organization_role"},
		directory.ErrAuditorHoldsNoDepartment:        {http.StatusConflict, "auditor_holds_no_department"},
		directory.ErrInvalidMembershipStatus:         {http.StatusBadRequest, "invalid_membership_status"},
		directory.ErrMembershipEnded:                 {http.StatusConflict, "membership_ended"},
		directory.ErrInvalidEndDate:                  {http.StatusBadRequest, "invalid_end_date"},
		directory.ErrMembershipStatusUnchanged:       {http.StatusConflict, "membership_status_unchanged"},
		organizations.ErrInvalidDepartmentStatus:     {http.StatusBadRequest, "invalid_department_status"},
		organizations.ErrDepartmentStatusUnchanged:   {http.StatusConflict, "department_status_unchanged"},
		organizations.ErrInvalidOrganizationStatus:   {http.StatusBadRequest, "invalid_organization_status"},
		organizations.ErrOrganizationStatusUnchanged: {http.StatusConflict, "organization_status_unchanged"},
		organizations.ErrAdminRecoveryHold:           {http.StatusForbidden, "admin_recovery_hold"},
		identity.ErrAdminNeedsAuthenticator:          {http.StatusConflict, "admin_needs_authenticator"},
		directory.ErrHoldUnavailable:                 {http.StatusGone, "admin_recovery_hold_unavailable"},
		directory.ErrAppointmentUnavailable:          {http.StatusGone, "admin_appointment_unavailable"},
		directory.ErrOrganizationNotActive:           {http.StatusConflict, "organization_not_active"},
		identity.ErrPlatformAdminRequired:            {http.StatusForbidden, "platform_admin_required"},
		identity.ErrEmailInUse:                       {http.StatusConflict, "email_in_use"},
		identity.ErrInvitationUnavailable:            {http.StatusGone, "invitation_unavailable"},
		identity.ErrSelfAuthorization:                {http.StatusForbidden, "self_authorization"},
		identity.ErrRecoveryAuthorizationRequired:    {http.StatusForbidden, "recovery_authorization_required"},
		identity.ErrPlatformAdminNotFound:            {http.StatusNotFound, "platform_admin_not_found"},
		identity.ErrUserNotFound:                     {http.StatusNotFound, "user_not_found"},
		identity.ErrSelfBlock:                        {http.StatusConflict, "self_block"},
	}
	requests := []struct{ method, path, body string }{
		{http.MethodPost, "/password-recovery", `{"email":"a@example.com"}`},
		{http.MethodGet, "/password-recovery/token", ""},
		{http.MethodPost, "/password-recovery/token", `{"password":"p","code":"1"}`},
		{http.MethodPost, "/session/authenticator", ""},
		{http.MethodPost, "/session/authenticator/confirmation", `{"code":"1"}`},
		{http.MethodPut, "/organizations/o/memberships/m/status", `{"status":"ended"}`},
		{http.MethodPut, "/organizations/o/memberships/m/end-date", `{"ends_at":null}`},
		{http.MethodPost, "/password-recovery/token/new-second-factor", `{"password":"p","second_factor":"x"}`},
		{http.MethodPost, "/password-recovery/token/new-second-factor/confirmation", `{"code":"1"}`},
		{http.MethodGet, "/admin-recovery-holds/token", ""},
		{http.MethodPost, "/admin-recovery-holds/token/cancellation", ""},
		{http.MethodPost, "/organizations/o/admin-departure", `{}`},
		{http.MethodPost, "/organizations/o/admin-appointments", `{"email":"a@example.com"}`},
		{http.MethodGet, "/admin-appointments/token", ""},
		{http.MethodPost, "/admin-appointments/token/confirmation", ""},
		{http.MethodPut, "/organizations/o/contact", `{"email":"a@example.com"}`},
		{http.MethodPost, "/platform/admins", `{"email":"a@example.com"}`},
		{http.MethodGet, "/platform/admins", ""},
		{http.MethodPost, "/platform/admins/u/recovery-authorization", ""},
		{http.MethodPost, "/platform-admin-invitations/token/account", `{"password":"p"}`},
		{http.MethodPost, "/platform-admin-invitations/token/acceptance", `{"code":"1"}`},
		{http.MethodPut, "/platform/blocks", `{"email":"a@example.com","blocked":true}`},
	}
	for err, want := range cases {
		handler := accountHandler(err)
		for _, request := range requests {
			res := do(handler, request.method, request.path, request.body, "session-token")
			if res.Code != want.status || jsonErrorCode(t, res) != want.code {
				t.Errorf("%s %s with %v: %d %s", request.method, request.path, err, res.Code, res.Body.String())
			}
		}
	}
}

func TestFunctionalAccountRoutesAnswerOnSuccess(t *testing.T) {
	handler := accountHandler(nil)
	cases := []struct {
		method, path, body string
		status             int
	}{
		{http.MethodPost, "/password-recovery", `{"email":"a@example.com"}`, http.StatusAccepted},
		{http.MethodGet, "/password-recovery/token", "", http.StatusOK},
		{http.MethodPost, "/password-recovery/token", `{"password":"p","code":"1"}`, http.StatusNoContent},
		{http.MethodPost, "/session/authenticator/confirmation", `{"code":"1"}`, http.StatusNoContent},
		{http.MethodPut, "/organizations/o/memberships/m/end-date", `{"ends_at":"2027-01-01T00:00:00Z"}`, http.StatusOK},
		{http.MethodPost, "/password-recovery/token/new-second-factor", `{"password":"p","second_factor":"x"}`, http.StatusOK},
		{http.MethodPost, "/password-recovery/token/new-second-factor/confirmation", `{"code":"1"}`, http.StatusNoContent},
		{http.MethodGet, "/admin-recovery-holds/token", "", http.StatusOK},
		{http.MethodPost, "/admin-recovery-holds/token/cancellation", "", http.StatusNoContent},
		{http.MethodPost, "/organizations/o/admin-departure", `{}`, http.StatusNoContent},
		{http.MethodPost, "/organizations/o/admin-appointments", `{"email":"a@example.com"}`, http.StatusAccepted},
		{http.MethodGet, "/admin-appointments/token", "", http.StatusOK},
		{http.MethodPost, "/admin-appointments/token/confirmation", "", http.StatusNoContent},
		{http.MethodPut, "/organizations/o/contact", `{"email":"a@example.com"}`, http.StatusAccepted},
		{http.MethodPost, "/platform/admins", `{"email":"a@example.com"}`, http.StatusAccepted},
		{http.MethodGet, "/platform/admins", "", http.StatusOK},
		{http.MethodPost, "/platform/admins/u/recovery-authorization", "", http.StatusNoContent},
		{http.MethodPost, "/platform-admin-invitations/token/account", `{"password":"p"}`, http.StatusOK},
		{http.MethodPost, "/platform-admin-invitations/token/acceptance", `{"code":"1"}`, http.StatusCreated},
		{http.MethodPut, "/platform/blocks", `{"email":"a@example.com","blocked":true}`, http.StatusNoContent},
	}
	for _, c := range cases {
		if res := do(handler, c.method, c.path, c.body, "session-token"); res.Code != c.status {
			t.Errorf("%s %s: %d %s", c.method, c.path, res.Code, res.Body.String())
		}
	}
}

func jsonErrorCode(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", recorder.Body.String(), err)
	}
	return body.Error.Code
}

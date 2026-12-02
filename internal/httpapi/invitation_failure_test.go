package httpapi_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func TestFunctionalInvitationFailuresExplainTheNextStep(t *testing.T) {
	cases := map[string]struct {
		err    error
		status int
		code   string
		hint   string
	}{
		"unavailable":     {directory.ErrInvitationUnavailable, http.StatusGone, "invitation_unavailable", "send a new one"},
		"expired":         {directory.ErrInvitationExpired, http.StatusGone, "invitation_expired", "resend"},
		"code invalid":    {directory.ErrEmailCodeInvalid, http.StatusUnauthorized, "email_code_invalid", "try again"},
		"code not active": {directory.ErrEmailCodeNotActive, http.StatusConflict, "email_code_not_active", "new code"},
		"proof":           {directory.ErrProofInvalid, http.StatusForbidden, "email_proof_invalid", "Confirm the code"},
		"not set up":      {directory.ErrAccountNotSetUp, http.StatusConflict, "account_not_set_up", "password"},
		"authenticator":   {directory.ErrAuthenticatorCodeInvalid, http.StatusUnauthorized, "authenticator_code_invalid", "authenticator app"},
		"account exists":  {directory.ErrAccountExists, http.StatusConflict, "account_exists", "current password"},
		"platform admin":  {directory.ErrPlatformAdminCannotHoldMembership, http.StatusConflict, "platform_admin_cannot_be_member", "different email"},
		"no org":          {directory.ErrOrganizationNotFound, http.StatusNotFound, "organization_not_found", "identifier"},
		"not pending":     {directory.ErrOrganizationNotPending, http.StatusConflict, "organization_not_pending", "already active"},
		"still valid":     {directory.ErrInvitationStillValid, http.StatusConflict, "invitation_still_valid", "expires"},
		"invitee email":   {directory.ErrInvalidInviteeEmail, http.StatusBadRequest, "invalid_invitee_email", "name@example.com"},
		"name":            {directory.ErrInvalidName, http.StatusBadRequest, "invalid_name", "120"},
		"job title":       {directory.ErrInvalidJobTitle, http.StatusBadRequest, "invalid_job_title", "120"},
		"short password":  {identity.ErrPasswordTooShort, http.StatusBadRequest, "password_too_short", "at least 8 characters"},
		"long password":   {identity.ErrPasswordTooLong, http.StatusBadRequest, "password_too_long", "128"},
		"known password":  {identity.ErrPasswordTooWellKnown, http.StatusBadRequest, "password_too_well_known", "too well known"},
		"platform only":   {organizations.ErrPlatformAdminRequired, http.StatusForbidden, "platform_admin_required", "Platform Admin"},
	}
	routes := map[string]string{
		"invite": "POST /organizations/org/first-admin-invitation",
		"view":   "GET /invitations/t",
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			for _, route := range routes {
				method, path, _ := strings.Cut(route, " ")
				stub := &stubInvitations{err: test.err}
				recorder := do(invitationHandler(stub), method, path, `{"email":"a@b.example"}`, "session")
				var body struct {
					Error struct{ Code, Message string }
				}
				if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode %q: %v", recorder.Body.String(), err)
				}
				if recorder.Code != test.status || body.Error.Code != test.code ||
					!strings.Contains(body.Error.Message, test.hint) {
					t.Errorf("%s: status %d, body %s", route, recorder.Code, recorder.Body.String())
				}
			}
		})
	}
}

func TestFunctionalLimitedClientsAreToldWhenToRetry(t *testing.T) {
	for retry, want := range map[time.Duration]struct{ seconds, message string }{
		31 * time.Minute:                 {"1860", "Try again in 31 minute(s)."},
		90*time.Second + time.Nanosecond: {"91", "Try again in 2 minute(s)."},
		time.Nanosecond:                  {"1", "Try again in 1 minute(s)."},
	} {
		stub := &stubInvitations{err: &directory.TooManyAttemptsError{RetryAfter: retry}}
		recorder := do(invitationHandler(stub), http.MethodGet, "/invitations/t", "", "")
		if recorder.Code != http.StatusTooManyRequests || recorder.Header().Get("Retry-After") != want.seconds {
			t.Errorf("%v: status %d, Retry-After %q", retry, recorder.Code, recorder.Header().Get("Retry-After"))
		}
		if !strings.Contains(recorder.Body.String(), "too_many_attempts") || !strings.Contains(recorder.Body.String(), want.message) {
			t.Errorf("body = %s", recorder.Body.String())
		}
	}
}

func TestFunctionalUnexpectedInvitationFailuresAreInternalErrors(t *testing.T) {
	stub := &stubInvitations{err: errors.New("database down")}
	recorder := do(invitationHandler(stub), http.MethodGet, "/invitations/t", "", "")
	if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "database") {
		t.Errorf("status %d, body %s", recorder.Code, recorder.Body.String())
	}
}

func TestFunctionalInvitationRequestBodiesAreStrict(t *testing.T) {
	routes := []string{
		"POST /organizations/org/first-admin-invitation",
		"POST /invitations/t/email-code/confirmation",
		"POST /invitations/t/account",
		"POST /invitations/t/acceptance",
	}
	bodies := map[string]string{
		"unknown field": `{"unexpected":"x"}`,
		"truncated":     `{"email":`,
		"trailing":      `{"code":"1"} {"code":"2"}`,
		"too large":     `{"code":"` + strings.Repeat("a", 5000) + `"}`,
	}
	for _, route := range routes {
		method, path, _ := strings.Cut(route, " ")
		for name, body := range bodies {
			stub := &stubInvitations{}
			recorder := do(invitationHandler(stub), method, path, body, "session")
			if recorder.Code != http.StatusBadRequest && recorder.Code != http.StatusRequestEntityTooLarge || len(stub.calls) != 0 {
				t.Errorf("%s %s: status %d, calls %d", route, name, recorder.Code, len(stub.calls))
			}
		}
	}
}

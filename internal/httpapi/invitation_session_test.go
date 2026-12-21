package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
)

func TestFunctionalAcceptingAnInvitationReturnsTheSessionInTheBodyAndInTheWebCookie(t *testing.T) {
	recorder := do(invitationHandler(&stubInvitations{}), http.MethodPost, "/invitations/t/acceptance", `{"code":"654321"}`, "proof")

	cookie := cookieNamed(recorder, sessionCookieName)
	if recorder.Code != http.StatusCreated || jsonField(t, recorder, "session_token") != "new-session-token" ||
		jsonField(t, recorder, "active_organization_id") != "organization-1" {
		t.Fatalf("accept: %d %s", recorder.Code, recorder.Body)
	}
	if cookie == nil || cookie.Value != "new-session-token" || !cookie.HttpOnly || !cookie.Secure ||
		cookie.SameSite != http.SameSiteStrictMode || !cookie.Expires.Equal(invitationExpiry()) {
		t.Fatalf("cookie %+v", cookie)
	}
}

func TestFunctionalARefusedAcceptanceSetsNoCookie(t *testing.T) {
	recorder := do(invitationHandler(&stubInvitations{err: directory.ErrProofInvalid}), http.MethodPost, "/invitations/t/acceptance", `{"code":"1"}`, "proof")

	if cookies := recorder.Result().Header["Set-Cookie"]; len(cookies) != 0 || recorder.Code == http.StatusCreated {
		t.Fatalf("status %d, cookies %v", recorder.Code, cookies)
	}
}

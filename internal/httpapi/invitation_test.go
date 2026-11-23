package httpapi_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/httpapi"
)

func TestFunctionalAPlatformAdminInvitesTheFirstOrganizationAdmin(t *testing.T) {
	stub := &stubInvitations{}
	recorder := do(invitationHandler(stub), http.MethodPost, "/organizations/org-7/first-admin-invitation",
		`{"email":"first@example.com"}`, "session")

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}
	call := stub.calls[0]
	if call.actor != "admin" || call.organization != "org-7" || call.text != "first@example.com" {
		t.Errorf("call = %+v", call)
	}
	if jsonField(t, recorder, "invitation_id") != "invitation-9" || jsonField(t, recorder, "expires_at") != "2026-11-29T12:00:00Z" {
		t.Errorf("body = %s", recorder.Body.String())
	}
}

func TestFunctionalInvitingRequiresALogin(t *testing.T) {
	stub := &stubInvitations{}
	recorder := do(invitationHandler(stub), http.MethodPost, "/organizations/org-7/first-admin-invitation",
		`{"email":"first@example.com"}`, "")
	if recorder.Code != http.StatusUnauthorized || len(stub.calls) != 0 {
		t.Errorf("status %d, calls %d", recorder.Code, len(stub.calls))
	}
}

func TestFunctionalTheInvitedPersonWalksTheJourneyOneActionPerStep(t *testing.T) {
	stub := &stubInvitations{}
	handler := invitationHandler(stub)
	const token = "the-link-token"

	view := do(handler, http.MethodGet, "/invitations/"+token, "", "")
	if view.Code != http.StatusOK || jsonField(t, view, "organization_name") != "Prefeitura de Exemplo" ||
		jsonField(t, view, "role") != "organization_admin" || jsonField(t, view, "invited_by") != "nicfilms@example.com" ||
		jsonField(t, view, "expires_at") != "2026-11-29T12:00:00Z" {
		t.Errorf("view: %d %s", view.Code, view.Body.String())
	}
	code := do(handler, http.MethodPost, "/invitations/"+token+"/email-code", "", "")
	if code.Code != http.StatusNoContent {
		t.Errorf("send code: %d %s", code.Code, code.Body.String())
	}
	confirm := do(handler, http.MethodPost, "/invitations/"+token+"/email-code/confirmation", `{"code":"123456"}`, "")
	if confirm.Code != http.StatusOK || jsonField(t, confirm, "proof_token") != "proof-token-value" {
		t.Errorf("confirm: %d %s", confirm.Code, confirm.Body.String())
	}
	account := do(handler, http.MethodPost, "/invitations/"+token+"/account",
		`{"name":"Ana","job_title":"Secretary","password":"a long passphrase"}`, "proof-token-value")
	if account.Code != http.StatusOK || jsonField(t, account, "authenticator_uri") != "otpauth://totp/meet-flow:a?secret=ABC" {
		t.Errorf("account: %d %s", account.Code, account.Body.String())
	}
	accept := do(handler, http.MethodPost, "/invitations/"+token+"/acceptance", `{"code":"654321"}`, "proof-token-value")
	if accept.Code != http.StatusCreated {
		t.Errorf("accept: %d %s", accept.Code, accept.Body.String())
	}

	want := []invitationCall{
		{client: "192.0.2.1", token: token},
		{client: "192.0.2.1", token: token},
		{client: "192.0.2.1", token: token, text: "123456"},
		{client: "192.0.2.1", token: token, proof: "proof-token-value",
			account: directory.AccountInput{Name: "Ana", JobTitle: "Secretary", Password: "a long passphrase"}},
		{client: "192.0.2.1", token: token, proof: "proof-token-value", text: "654321"},
	}
	for i, got := range stub.calls {
		if got != want[i] {
			t.Errorf("call %d = %+v, want %+v", i, got, want[i])
		}
	}
}

func TestFunctionalTheClientIsTheConnectionNeverAForwardedHeader(t *testing.T) {
	stub := &stubInvitations{}
	request := httptest.NewRequest(http.MethodGet, "/invitations/t", nil)
	request.Header.Set("X-Forwarded-For", "203.0.113.50")
	request.Header.Set("Forwarded", "for=203.0.113.51")
	request.RemoteAddr = "198.51.100.4:5000"
	invitationHandler(stub).ServeHTTP(httptest.NewRecorder(), request)
	if stub.calls[0].client != "198.51.100.4" {
		t.Errorf("client = %q", stub.calls[0].client)
	}
	request.RemoteAddr = "unix-socket"
	invitationHandler(stub).ServeHTTP(httptest.NewRecorder(), request)
	if stub.calls[1].client != "unix-socket" {
		t.Errorf("client = %q", stub.calls[1].client)
	}
}

func TestFunctionalJourneyStepsWithoutAProofPassNoneOn(t *testing.T) {
	stub := &stubInvitations{}
	do(invitationHandler(stub), http.MethodPost, "/invitations/t/acceptance", `{"code":"1"}`, "")
	do(invitationHandler(stub), http.MethodPost, "/invitations/t/account", `{"name":"a","job_title":"","password":"p"}`, "")
	for _, call := range stub.calls {
		if call.proof != "" {
			t.Errorf("call = %+v", call)
		}
	}
}

func TestFunctionalInvitationRoutesAreAbsentWithoutTheInvitationServices(t *testing.T) {
	handler := httpapi.NewHandler(sessionAuthenticator{}, failingOrganizations{}, slog.New(slog.DiscardHandler))
	if recorder := do(handler, http.MethodGet, "/invitations/t", "", ""); recorder.Code != http.StatusNotFound {
		t.Errorf("status %d", recorder.Code)
	}
}

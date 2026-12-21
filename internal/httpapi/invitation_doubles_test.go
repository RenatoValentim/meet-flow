package httpapi_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/httpapi"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func invitationExpiry() time.Time { return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC) }

type invitationCall struct {
	actor        identity.UserID
	organization organizations.ID
	client       string
	token        string
	proof        string
	text         string
	account      directory.AccountInput
}

type stubInvitations struct {
	calls []invitationCall
	err   error
}

func (s *stubInvitations) InviteFirstAdmin(
	_ context.Context, actor identity.UserID, organization organizations.ID, email string,
) (directory.InvitationSent, error) {
	s.calls = append(s.calls, invitationCall{actor: actor, organization: organization, text: email})
	return directory.InvitationSent{ID: "invitation-9", ExpiresAt: invitationExpiry()}, s.err
}

func (s *stubInvitations) ViewInvitation(_ context.Context, client, token string) (directory.InvitationView, error) {
	s.calls = append(s.calls, invitationCall{client: client, token: token})
	return directory.InvitationView{
		OrganizationName: "Prefeitura de Exemplo", Role: directory.RoleOrganizationAdmin,
		InvitedBy: "nicfilms@example.com", ExpiresAt: invitationExpiry(),
	}, s.err
}

func (s *stubInvitations) SendEmailCode(_ context.Context, client, token string) error {
	s.calls = append(s.calls, invitationCall{client: client, token: token})
	return s.err
}

func (s *stubInvitations) ConfirmEmailCode(_ context.Context, client, token, code string) (identity.Token, error) {
	s.calls = append(s.calls, invitationCall{client: client, token: token, text: code})
	return "proof-token-value", s.err
}

func (s *stubInvitations) SetUpAccount(
	_ context.Context, client, token, proof string, input directory.AccountInput,
) (string, error) {
	s.calls = append(s.calls, invitationCall{client: client, token: token, proof: proof, account: input})
	return "otpauth://totp/meet-flow:a?secret=ABC", s.err
}

func (s *stubInvitations) Accept(_ context.Context, client, token, proof, code string) (identity.IssuedToken, error) {
	s.calls = append(s.calls, invitationCall{client: client, token: token, proof: proof, text: code})
	if s.err != nil {
		return identity.IssuedToken{}, s.err
	}
	return identity.IssuedToken{Token: "new-session-token", ExpiresAt: invitationExpiry(), ActiveOrganization: "organization-1"}, nil
}

func (s *stubInvitations) InvitedEmailHasLogin(context.Context, string, string) (bool, error) {
	return false, nil
}

func (s *stubInvitations) AcceptWithLogin(
	_ context.Context, client, token, proof string, input directory.LoginAcceptanceInput,
) error {
	s.calls = append(s.calls, invitationCall{client: client, token: token, proof: proof, text: input.Code})
	return s.err
}

func invitationHandler(stub *stubInvitations) http.Handler {
	return httpapi.NewHandler(sessionAuthenticator{}, failingOrganizations{}, slog.New(slog.DiscardHandler),
		httpapi.WithInvitations(stub, stub, stub))
}

func do(handler http.Handler, method, path, body, bearer string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func jsonField(t *testing.T, recorder *httptest.ResponseRecorder, name string) string {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &fields); err != nil {
		t.Fatalf("decode %q: %v", recorder.Body.String(), err)
	}
	var text string
	if err := json.Unmarshal(fields[name], &text); err != nil {
		return string(fields[name])
	}
	return text
}

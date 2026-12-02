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

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/httpapi"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

type sessionAuthenticator struct{ failingAuthenticator }

func (sessionAuthenticator) Authenticate(context.Context, string) (identity.CurrentSession, error) {
	return identity.CurrentSession{UserID: "admin", ExpiresAt: time.Now()}, nil
}

type failingOrganizations struct{ err error }

func (f failingOrganizations) Create(
	context.Context, identity.UserID, organizations.NewOrganization,
) (organizations.Organization, error) {
	return organizations.Organization{}, f.err
}

func (f failingOrganizations) PlatformAuditRecords(context.Context, identity.UserID) ([]audit.Record, error) {
	return nil, f.err
}

func (f failingOrganizations) ChangeStatus(context.Context, identity.UserID, organizations.ID, string) (organizations.Status, error) {
	return "", f.err
}

func TestFunctionalAuditRecordFailuresAreReported(t *testing.T) {
	handler := httpapi.NewHandler(sessionAuthenticator{}, failingOrganizations{err: organizations.ErrPlatformAdminRequired},
		slog.New(slog.DiscardHandler))
	request := httptest.NewRequest(http.MethodGet, "/platform/audit-records", nil)
	request.Header.Set("Authorization", "Bearer token")
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Errorf("status %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestFunctionalOrganizationCreationFailuresExplainTheNextStep(t *testing.T) {
	tests := map[string]struct {
		err    error
		status int
		code   string
	}{
		"name":     {organizations.ErrInvalidName, http.StatusBadRequest, "invalid_organization_name"},
		"timezone": {organizations.ErrInvalidTimeZone, http.StatusBadRequest, "invalid_time_zone"},
		"contact":  {identity.ErrInvalidEmail, http.StatusBadRequest, "invalid_contact_email"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			handler := httpapi.NewHandler(sessionAuthenticator{}, failingOrganizations{err: test.err},
				slog.New(slog.DiscardHandler))
			request := httptest.NewRequest(http.MethodPost, "/organizations", strings.NewReader(`{}`))
			request.Header.Set("Authorization", "Bearer token")
			recorder := httptest.NewRecorder()

			handler.ServeHTTP(recorder, request)

			var body struct {
				Error struct{ Code, Message string }
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode %q: %v", recorder.Body.String(), err)
			}
			if recorder.Code != test.status || body.Error.Code != test.code || body.Error.Message == "" {
				t.Errorf("status %d, body %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

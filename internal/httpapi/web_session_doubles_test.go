package httpapi_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"

	"github.com/RenatoValentim/meet-flow/internal/httpapi"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

type recordingAuthenticator struct {
	failingAuthenticator
	authenticated []string
	ended         []string
}

func (r *recordingAuthenticator) CompleteLogin(context.Context, string, string) (identity.IssuedToken, error) {
	return identity.IssuedToken{Token: cookieSessionID, ExpiresAt: sessionEnd()}, nil
}

func (r *recordingAuthenticator) Authenticate(_ context.Context, token string) (identity.CurrentSession, error) {
	r.authenticated = append(r.authenticated, token)
	return identity.CurrentSession{UserID: "admin", ExpiresAt: sessionEnd()}, nil
}

func (r *recordingAuthenticator) EndSession(_ context.Context, token string) error {
	r.ended = append(r.ended, token)
	return nil
}

type recordingChooser struct{ tokens []string }

func (c *recordingChooser) ChooseOrganization(_ context.Context, token, _ string) (identity.CurrentSession, error) {
	c.tokens = append(c.tokens, token)
	return identity.CurrentSession{UserID: "admin", ExpiresAt: sessionEnd()}, nil
}

func (c *recordingChooser) UsableOrganizations(context.Context, identity.CurrentSession) ([]identity.OrganizationChoice, error) {
	return nil, nil
}

type noOrganizationViewer struct{}

func (noOrganizationViewer) Find(context.Context, organizations.ID, organizations.ID) (organizations.Organization, error) {
	return organizations.Organization{}, nil
}

func webHandler(authenticator httpapi.Authenticator, options ...httpapi.Option) http.Handler {
	return httpapi.NewHandler(authenticator, failingOrganizations{}, slog.New(slog.DiscardHandler),
		append(options, httpapi.WithPublicOrigin(appOrigin))...)
}

func withCookie(request *http.Request) *http.Request {
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: cookieSessionID})
	return request
}

func cookieNamed(recorder *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

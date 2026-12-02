package httpapi_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/httpapi"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

type failingAuthenticator struct {
	err error
}

func (f failingAuthenticator) BeginLogin(context.Context, string, string) (identity.IssuedToken, error) {
	return identity.IssuedToken{}, f.err
}

func (f failingAuthenticator) CompleteLogin(context.Context, string, string) (identity.IssuedToken, error) {
	return identity.IssuedToken{}, f.err
}

func (f failingAuthenticator) Authenticate(context.Context, string) (identity.CurrentSession, error) {
	return identity.CurrentSession{}, f.err
}

func (f failingAuthenticator) EndSession(context.Context, string) error {
	return f.err
}

func routes() []struct{ method, path, body string } {
	return []struct{ method, path, body string }{
		{http.MethodPost, "/login", `{"email":"a@b.example","password":"long enough"}`},
		{http.MethodPost, "/login/second-factor", `{"code":"123456"}`},
		{http.MethodGet, "/session", ""},
		{http.MethodDelete, "/session", ""},
	}
}

func serve(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer some-token")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestInternalFailuresAreLoggedAndNotDisclosed(t *testing.T) {
	var logs bytes.Buffer
	failure := errors.New("database detail that must stay private")
	handler := httpapi.NewHandler(failingAuthenticator{err: failure}, nil, slog.New(slog.NewJSONHandler(&logs, nil)))

	for _, route := range routes() {
		recorder := serve(handler, route.method, route.path, route.body)
		if recorder.Code != http.StatusInternalServerError {
			t.Errorf("%s %s: status %d", route.method, route.path, recorder.Code)
		}
		if strings.Contains(recorder.Body.String(), "database detail") {
			t.Errorf("%s %s disclosed the failure: %s", route.method, route.path, recorder.Body)
		}
	}
	if !strings.Contains(logs.String(), "database detail") {
		t.Errorf("failure was not logged: %s", logs.String())
	}
}

func TestBusyTellsTheClientWhenToRetry(t *testing.T) {
	handler := httpapi.NewHandler(failingAuthenticator{err: identity.ErrBusy}, nil, slog.New(slog.DiscardHandler))

	for _, route := range routes() {
		recorder := serve(handler, route.method, route.path, route.body)
		if recorder.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s: status %d", route.method, route.path, recorder.Code)
		}
		if recorder.Header().Get("Retry-After") == "" {
			t.Errorf("%s %s: no Retry-After", route.method, route.path)
		}
	}
}

func TestSecondFactorRequiresABearerToken(t *testing.T) {
	handler := httpapi.NewHandler(failingAuthenticator{}, nil, slog.New(slog.DiscardHandler))
	for _, header := range []string{"", "Bearer ", "Basic abc"} {
		request := httptest.NewRequest(http.MethodPost, "/login/second-factor", strings.NewReader(`{"code":"123456"}`))
		if header != "" {
			request.Header.Set("Authorization", header)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnauthorized {
			t.Errorf("header %q: status %d", header, recorder.Code)
		}
	}
}

func FuzzLoginBody(f *testing.F) {
	f.Add([]byte(`{"email":"a@b.example","password":"long enough"}`))
	f.Add([]byte(`{"email":1}`))
	f.Add([]byte(`{"email":"a","password":"b","role":"admin"}`))
	f.Add([]byte(`[]`))
	f.Add([]byte{0xff, 0x00})
	handler := httpapi.NewHandler(failingAuthenticator{err: identity.ErrInvalidCredentials}, nil, slog.New(slog.DiscardHandler))

	f.Fuzz(func(t *testing.T, body []byte) {
		request := httptest.NewRequest(http.MethodPost, "/login", bytes.NewReader(body))
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		switch recorder.Code {
		case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnauthorized:
		default:
			t.Fatalf("status %d for %q", recorder.Code, body)
		}
		if _, err := io.ReadAll(recorder.Body); err != nil {
			t.Fatalf("read body: %v", err)
		}
	})
}

func FuzzSecondFactorBody(f *testing.F) {
	f.Add([]byte(`{"code":"123456"}`))
	f.Add([]byte(`{"code":123456}`))
	f.Add([]byte(`{"code":"1","user_id":"x"}`))
	handler := httpapi.NewHandler(failingAuthenticator{err: identity.ErrInvalidSecondFactorCode}, nil, slog.New(slog.DiscardHandler))

	f.Fuzz(func(t *testing.T, body []byte) {
		request := httptest.NewRequest(http.MethodPost, "/login/second-factor", bytes.NewReader(body))
		request.Header.Set("Authorization", "Bearer some-token")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		switch recorder.Code {
		case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnauthorized:
		default:
			t.Fatalf("status %d for %q", recorder.Code, body)
		}
	})
}

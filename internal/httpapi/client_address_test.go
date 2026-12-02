package httpapi_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/httpapi"
)

func TestFunctionalForwardedAddressesAreTrustedOnlyFromTheConfiguredProxy(t *testing.T) {
	cases := []struct {
		name, proxy, remote, forwarded, want string
	}{
		{"no proxy configured", "", "198.51.100.7:4000", "203.0.113.9", "198.51.100.7"},
		{"request from the proxy", "10.0.0.1", "10.0.0.1:4000", "1.1.1.1, 203.0.113.9", "203.0.113.9"},
		{"request from elsewhere", "10.0.0.1", "198.51.100.7:4000", "203.0.113.9", "198.51.100.7"},
		{"proxy without the header", "10.0.0.1", "10.0.0.1:4000", "", "10.0.0.1"},
	}
	for _, c := range cases {
		stub := &stubInvitations{}
		handler := httpapi.NewHandler(failingAuthenticator{}, failingOrganizations{}, slog.New(slog.DiscardHandler),
			httpapi.WithInvitations(stub, stub, stub), httpapi.WithTrustedProxy(c.proxy))
		request := httptest.NewRequest(http.MethodGet, "/invitations/token", nil)
		request.RemoteAddr = c.remote
		if c.forwarded != "" {
			request.Header.Set("X-Forwarded-For", c.forwarded)
		}
		handler.ServeHTTP(httptest.NewRecorder(), request)
		if len(stub.calls) != 1 || stub.calls[0].client != c.want {
			t.Errorf("%s: calls %+v, want client %s", c.name, stub.calls, c.want)
		}
	}
}

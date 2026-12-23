package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFunctionalRoutesThatDoNotUseTheSessionIgnoreAStaleCookieAndItsOrigin(t *testing.T) {
	routes := []struct{ name, method, path, body string }{
		{"login", http.MethodPost, "/login", `{"email":"ana@example.org","password":"x"}`},
		{"second factor", http.MethodPost, "/login/second-factor", `{"code":"123456"}`},
	}
	for _, route := range routes {
		handler := webHandler(&recordingAuthenticator{})
		request := withCookie(httptest.NewRequest(route.method, route.path, strings.NewReader(route.body)))
		request.Header.Set("Authorization", "")
		recorder := httptest.NewRecorder()

		handler.ServeHTTP(recorder, request)

		if strings.Contains(recorder.Body.String(), `"origin_not_allowed"`) {
			t.Errorf("%s with a stale cookie and no Origin was refused: %s", route.name, recorder.Body)
		}
	}
}

func TestFunctionalSigningOutWithTheCookieRequiresTheAppOrigin(t *testing.T) {
	authenticator := &recordingAuthenticator{}
	handler := webHandler(authenticator)
	request := withCookie(httptest.NewRequest(http.MethodDelete, "/session", nil))
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden || len(authenticator.ended) != 0 {
		t.Errorf("status %d, ended %v", recorder.Code, authenticator.ended)
	}
}

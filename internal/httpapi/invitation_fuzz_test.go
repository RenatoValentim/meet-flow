package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
)

func FuzzInvitationToken(f *testing.F) {
	for _, seed := range []string{"", "short", strings.Repeat("A", 43), strings.Repeat("A", 44), "%00", "..", "a/b", "é", strings.Repeat("-", 43)} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, token string) {
		handler := invitationHandler(&stubInvitations{err: directory.ErrInvitationUnavailable})
		recorder := do(handler, http.MethodGet, "/invitations/"+url.PathEscape(token), "", "")
		if recorder.Code >= http.StatusInternalServerError {
			t.Fatalf("token %q: status %d", token, recorder.Code)
		}
	})
}

func FuzzInvitationRequestBodies(f *testing.F) {
	for _, seed := range []string{
		`{}`, `{"code":"123456"}`, `{"email":"a@b.example"}`, `{"name":"A","job_title":"B","password":"C"}`,
		`[]`, `null`, `"text"`, `{"code":1}`, `{"code":null}`, "\x00", `{"code":"` + strings.Repeat("a", 5000) + `"}`,
	} {
		f.Add(uint8(0), seed, "proof")
		f.Add(uint8(1), seed, "")
	}
	routes := []string{
		"POST /organizations/org/first-admin-invitation",
		"POST /invitations/t/email-code/confirmation",
		"POST /invitations/t/account",
		"POST /invitations/t/acceptance",
	}
	f.Fuzz(func(t *testing.T, route uint8, body, bearer string) {
		method, path, _ := strings.Cut(routes[int(route)%len(routes)], " ")
		recorder := do(invitationHandler(&stubInvitations{}), method, path, body, strings.ReplaceAll(bearer, "\n", ""))
		if recorder.Code >= http.StatusInternalServerError {
			t.Fatalf("body %q: status %d", body, recorder.Code)
		}
		if recorder.Body.Len() > 0 && !json.Valid(recorder.Body.Bytes()) {
			t.Fatalf("body %q: response is not JSON: %s", body, recorder.Body.String())
		}
	})
}

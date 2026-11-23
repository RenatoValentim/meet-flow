package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestFunctionalRequestLogRecordsTheResponseStatus(t *testing.T) {
	h := newHarness(t)
	h.createFirstAdmin()

	h.request(http.MethodPost, loginPath, "", credentialsBody(t, adminEmail, "not the right passphrase"))
	h.request(http.MethodPost, loginPath, "", `{"email":`)
	h.beginLogin()

	logs := h.logs.String()
	for _, status := range []string{`"status":401`, `"status":400`, `"status":200`} {
		if !strings.Contains(logs, status) {
			t.Errorf("logs lack %s: %s", status, logs)
		}
	}
}

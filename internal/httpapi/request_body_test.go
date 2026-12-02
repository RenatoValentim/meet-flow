package httpapi_test

import (
	"errors"
	"log/slog"
	"net/http"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/httpapi"
)

func TestLoginBodyMustBeASingleJSONDocument(t *testing.T) {
	handler := httpapi.NewHandler(failingAuthenticator{err: errors.New("must not be reached")}, nil, slog.New(slog.DiscardHandler))
	bodies := map[string]string{
		"trailing document": `{"email":"a@b.example","password":"long enough"} {"email":"c@d.example"}`,
		"trailing garbage":  `{"email":"a@b.example","password":"long enough"} x`,
		"truncated":         `{"email":"a@b.example"`,
	}

	for name, body := range bodies {
		if recorder := serve(handler, http.MethodPost, "/login", body); recorder.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want %d", name, recorder.Code, http.StatusBadRequest)
		}
	}
}

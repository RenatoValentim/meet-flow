package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type apiResponse struct {
	status int
	header http.Header
	body   []byte
}

func (r apiResponse) field(t *testing.T, name string) string {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(r.body, &fields); err != nil {
		t.Fatalf("decode body %q: %v", r.body, err)
	}
	var value string
	if err := json.Unmarshal(fields[name], &value); err != nil {
		t.Fatalf("read field %s from %q: %v", name, r.body, err)
	}
	return value
}

func (r apiResponse) errorCode(t *testing.T) string {
	t.Helper()
	var envelope struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(r.body, &envelope); err != nil {
		t.Fatalf("decode error body %q: %v", r.body, err)
	}
	if envelope.Error.Message == "" {
		t.Fatalf("error without a message: %s", r.body)
	}
	return envelope.Error.Code
}

func (h *harness) request(method, path, bearer, body string) apiResponse {
	h.t.Helper()
	req, err := http.NewRequest(method, h.server.URL+path, strings.NewReader(body))
	if err != nil {
		h.t.Fatalf("new request: %v", err)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	return h.do(req)
}

func (h *harness) do(req *http.Request) apiResponse {
	h.t.Helper()
	res, err := h.server.Client().Do(req)
	if err != nil {
		h.t.Fatalf("%s %s: %v", req.Method, req.URL.Path, err)
	}
	defer func() { _ = res.Body.Close() }()
	payload, err := io.ReadAll(res.Body)
	if err != nil {
		h.t.Fatalf("read body: %v", err)
	}
	return apiResponse{status: res.StatusCode, header: res.Header, body: payload}
}

func credentialsBody(t *testing.T, email, password string) string {
	t.Helper()
	body, err := json.Marshal(struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}{email, password})
	if err != nil {
		t.Fatalf("encode credentials: %v", err)
	}
	return string(body)
}

func codeBody(code string) string {
	return `{"code":"` + code + `"}`
}

func (h *harness) beginLogin() string {
	h.t.Helper()
	res := h.request(http.MethodPost, "/login", "", credentialsBody(h.t, adminEmail, adminPassword))
	if res.status != http.StatusOK {
		h.t.Fatalf("login status %d: %s", res.status, res.body)
	}
	return res.field(h.t, "login_attempt_token")
}

func (h *harness) logIn(secret []byte) string {
	h.t.Helper()
	attempt := h.beginLogin()
	res := h.request(http.MethodPost, "/login/second-factor", attempt, codeBody(h.code(secret)))
	if res.status != http.StatusCreated {
		h.t.Fatalf("second factor status %d: %s", res.status, res.body)
	}
	return res.field(h.t, "session_token")
}

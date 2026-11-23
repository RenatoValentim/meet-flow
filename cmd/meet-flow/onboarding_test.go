package main

import (
	"context"
	"net/http"
	"testing"
)

const (
	firstAdminEmail = "First.Admin@Exemplo.example"
	strongPassword  = "a sturdy passphrase 42"
	accountBody     = `{"name":"Ana Souza","job_title":"Secretary","password":"` + strongPassword + `"}`
)

type onboarding struct {
	h            *harness
	session      string
	organization string
	adminSecret  []byte
}

func newOnboarding(t *testing.T) *onboarding {
	t.Helper()
	h := newHarness(t)
	secret := h.createFirstAdmin()
	session := h.logIn(secret)
	res := h.request(http.MethodPost, "/organizations", session, newOrganizationBody)
	if res.status != http.StatusCreated {
		t.Fatalf("create organization: %d %s", res.status, res.body)
	}
	return &onboarding{h: h, session: session, organization: res.field(t, "id"), adminSecret: secret}
}

func (o *onboarding) invite(email string) apiResponse {
	o.h.t.Helper()
	return o.h.request(http.MethodPost, "/organizations/"+o.organization+"/first-admin-invitation", o.session,
		`{"email":"`+email+`"}`)
}

func (o *onboarding) invitedToken(t *testing.T) string {
	t.Helper()
	if res := o.invite(firstAdminEmail); res.status != http.StatusCreated {
		t.Fatalf("invite: %d %s", res.status, res.body)
	}
	return tokenFromLink(o.h.mail.lastInvitation().Link)
}

func (o *onboarding) confirmEmail(t *testing.T, token string) string {
	t.Helper()
	if res := o.h.request(http.MethodPost, "/invitations/"+token+"/email-code", "", ""); res.status != http.StatusNoContent {
		t.Fatalf("send code: %d %s", res.status, res.body)
	}
	body := codeBody(o.h.mail.lastCode().Code)
	res := o.h.request(http.MethodPost, "/invitations/"+token+"/email-code/confirmation", "", body)
	if res.status != http.StatusOK {
		t.Fatalf("confirm code: %d %s", res.status, res.body)
	}
	return res.field(t, "proof_token")
}

func (o *onboarding) setUpAccount(t *testing.T, token, proof string) []byte {
	t.Helper()
	res := o.h.request(http.MethodPost, "/invitations/"+token+"/account", proof, accountBody)
	if res.status != http.StatusOK {
		t.Fatalf("set up account: %d %s", res.status, res.body)
	}
	return secretFromOutput(t, res.field(t, "authenticator_uri"))
}

func (o *onboarding) organizationStatus(t *testing.T) string {
	t.Helper()
	var status string
	err := o.h.pool.QueryRow(context.Background(), `SELECT status FROM organizations WHERE id = $1`, o.organization).Scan(&status)
	if err != nil {
		t.Fatalf("read status: %v", err)
	}
	return status
}

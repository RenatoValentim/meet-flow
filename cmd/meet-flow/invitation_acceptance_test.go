package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAcceptanceTheFirstOrganizationAdminActivatesTheOrganization(t *testing.T) {
	o := newOnboarding(t)
	token := o.invitedToken(t)
	invitation := o.h.mail.lastInvitation()
	if invitation.To != "first.admin@exemplo.example" || !strings.HasPrefix(invitation.Link, testBaseURL+"/invitations/") {
		t.Fatalf("invitation email = %+v", invitation)
	}
	if want := o.h.clock.Now().Add(7 * 24 * time.Hour); !invitation.ExpiresAt.Equal(want) {
		t.Errorf("expires %v, want %v", invitation.ExpiresAt, want)
	}
	if got := o.organizationStatus(t); got != "pending" {
		t.Fatalf("status before acceptance = %s", got)
	}

	view := o.h.request(http.MethodGet, "/invitations/"+token, "", "")
	if view.status != http.StatusOK || view.field(t, "organization_name") != "Prefeitura de Exemplo" ||
		view.field(t, "role") != "organization_admin" || view.field(t, "invited_by") != adminEmail {
		t.Fatalf("view: %d %s", view.status, view.body)
	}
	proof := o.confirmEmail(t, token)
	if o.h.mail.lastCode().To != "first.admin@exemplo.example" {
		t.Errorf("the code went to %s", o.h.mail.lastCode().To)
	}
	secret := o.setUpAccount(t, token, proof)
	accept := o.h.request(http.MethodPost, "/invitations/"+token+"/acceptance", proof, codeBody(o.h.code(secret)))

	if accept.status != http.StatusCreated {
		t.Fatalf("accept: %d %s", accept.status, accept.body)
	}
	if got := o.organizationStatus(t); got != "active" {
		t.Errorf("status after acceptance = %s", got)
	}
	var role, name, title, membershipStatus string
	err := o.h.pool.QueryRow(context.Background(), `SELECT m.organization_role, m.name, m.job_title, m.status
		FROM memberships m JOIN users u ON u.id = m.user_id
		WHERE u.email = 'first.admin@exemplo.example' AND m.organization_id = $1`, o.organization).
		Scan(&role, &name, &title, &membershipStatus)
	if err != nil || role != "organization_admin" || name != "Ana Souza" || title != "Secretary" || membershipStatus != "active" {
		t.Errorf("membership %s %s %s %s, error %v", role, name, title, membershipStatus, err)
	}
	records := o.h.request(http.MethodGet, "/platform/audit-records", o.session, "")
	if !strings.Contains(string(records.body), "organization_admin_invited") {
		t.Errorf("the appointment left no Audit Record: %s", records.body)
	}
}

func TestAcceptanceAnInvitationWorksOnceAndOnlyOnceAcceptedItsLinkIsDead(t *testing.T) {
	o := newOnboarding(t)
	token := o.invitedToken(t)
	proof := o.confirmEmail(t, token)
	secret := o.setUpAccount(t, token, proof)
	accept := func() apiResponse {
		return o.h.request(http.MethodPost, "/invitations/"+token+"/acceptance", proof, codeBody(o.h.code(secret)))
	}
	if res := accept(); res.status != http.StatusCreated {
		t.Fatalf("first accept: %d %s", res.status, res.body)
	}

	for name, res := range map[string]apiResponse{
		"accept again": accept(),
		"view":         o.h.request(http.MethodGet, "/invitations/"+token, "", ""),
		"send code":    o.h.request(http.MethodPost, "/invitations/"+token+"/email-code", "", ""),
	} {
		if res.status != http.StatusGone || res.errorCode(t) != "invitation_unavailable" ||
			!strings.Contains(string(res.body), "send a new one") {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
}

func TestAcceptanceOpeningTheLinkConsumesNothing(t *testing.T) {
	o := newOnboarding(t)
	token := o.invitedToken(t)
	for range 3 {
		if res := o.h.request(http.MethodGet, "/invitations/"+token, "", ""); res.status != http.StatusOK {
			t.Fatalf("view: %d %s", res.status, res.body)
		}
	}
	proof := o.confirmEmail(t, token)
	secret := o.setUpAccount(t, token, proof)
	res := o.h.request(http.MethodPost, "/invitations/"+token+"/acceptance", proof, codeBody(o.h.code(secret)))
	if res.status != http.StatusCreated {
		t.Errorf("accept after scanners opened the link: %d %s", res.status, res.body)
	}
}

func TestAcceptanceAnExpiredInvitationCanBeResentAndTheNewLinkWorks(t *testing.T) {
	o := newOnboarding(t)
	oldToken := o.invitedToken(t)
	if res := o.invite(firstAdminEmail); res.status != http.StatusConflict || res.errorCode(t) != "invitation_still_valid" {
		t.Fatalf("resend while valid: %d %s", res.status, res.body)
	}
	o.h.clock.advance(7 * 24 * time.Hour)
	o.session = o.h.logIn(o.adminSecret)

	expired := o.h.request(http.MethodGet, "/invitations/"+oldToken, "", "")
	if expired.status != http.StatusGone || expired.errorCode(t) != "invitation_expired" ||
		!strings.Contains(string(expired.body), "resend") {
		t.Fatalf("expired view: %d %s", expired.status, expired.body)
	}
	if res := o.invite(firstAdminEmail); res.status != http.StatusCreated {
		t.Fatalf("resend: %d %s", res.status, res.body)
	}
	newToken := tokenFromLink(o.h.mail.lastInvitation().Link)

	proof := o.confirmEmail(t, newToken)
	secret := o.setUpAccount(t, newToken, proof)
	res := o.h.request(http.MethodPost, "/invitations/"+newToken+"/acceptance", proof, codeBody(o.h.code(secret)))
	if newToken == oldToken || res.status != http.StatusCreated {
		t.Errorf("accept via the resent link: %d %s", res.status, res.body)
	}
}

func TestAcceptanceAcceptingAnInvitationLandsSignedInInTheNewOrganization(t *testing.T) {
	o := newOnboarding(t)
	token := o.invitedToken(t)
	proof := o.confirmEmail(t, token)
	secret := o.setUpAccount(t, token, proof)

	accept := o.h.request(http.MethodPost, "/invitations/"+token+"/acceptance", proof, codeBody(o.h.code(secret)))

	session := accept.field(t, "session_token")
	current := o.h.request(http.MethodGet, "/session", session, "")
	if accept.status != http.StatusCreated || session == "" || session == proof || accept.field(t, "active_organization_id") != o.organization ||
		current.status != http.StatusOK {
		t.Fatalf("accept: %d %s, session: %d %s", accept.status, accept.body, current.status, current.body)
	}
	if again := o.h.request(http.MethodGet, "/session", proof, ""); again.status != http.StatusUnauthorized {
		t.Fatalf("the proof token works as a session: %d", again.status)
	}
}

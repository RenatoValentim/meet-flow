package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAcceptanceAForwardedLinkIsUselessWithoutTheMailbox(t *testing.T) {
	o := newOnboarding(t)
	token := o.invitedToken(t)

	for name, res := range map[string]apiResponse{
		"account without a proof": o.h.request(http.MethodPost, "/invitations/"+token+"/account", "", accountBody),
		"account with a made-up proof": o.h.request(http.MethodPost, "/invitations/"+token+"/account",
			strings.Repeat("A", 43), accountBody),
		"acceptance without a proof": o.h.request(http.MethodPost, "/invitations/"+token+"/acceptance", "", codeBody("123456")),
		"guessed email code": func() apiResponse {
			o.h.request(http.MethodPost, "/invitations/"+token+"/email-code", "", "")
			wrong := "000000"
			if o.h.mail.lastCode().Code == wrong {
				wrong = "111111"
			}
			return o.h.request(http.MethodPost, "/invitations/"+token+"/email-code/confirmation", "", codeBody(wrong))
		}(),
	} {
		code := res.errorCode(t)
		if res.status < 400 || (code != "email_proof_invalid" && code != "email_code_invalid") {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	var users int
	err := o.h.pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE email LIKE '%exemplo.example'`).Scan(&users)
	if err != nil || users != 0 {
		t.Errorf("users created for the forwarded link: %d, error %v", users, err)
	}
}

func TestAcceptanceFiveWrongEmailCodesRequireANewCode(t *testing.T) {
	o := newOnboarding(t)
	token := o.invitedToken(t)
	o.h.request(http.MethodPost, "/invitations/"+token+"/email-code", "", "")
	right := o.h.mail.lastCode().Code
	wrong := "000000"
	if right == wrong {
		wrong = "111111"
	}
	for range 5 {
		res := o.h.request(http.MethodPost, "/invitations/"+token+"/email-code/confirmation", "", codeBody(wrong))
		if res.errorCode(t) != "email_code_invalid" {
			t.Fatalf("wrong guess: %d %s", res.status, res.body)
		}
	}

	locked := o.h.request(http.MethodPost, "/invitations/"+token+"/email-code/confirmation", "", codeBody(right))
	if locked.status != http.StatusConflict || locked.errorCode(t) != "email_code_not_active" {
		t.Fatalf("right code after five misses: %d %s", locked.status, locked.body)
	}
	o.confirmEmail(t, token)
}

func TestAcceptanceEmailCodesExpireAfterTenMinutesAndAreSentAtMostThreeTimesPer15Minutes(t *testing.T) {
	o := newOnboarding(t)
	token := o.invitedToken(t)
	for range 3 {
		if res := o.h.request(http.MethodPost, "/invitations/"+token+"/email-code", "", ""); res.status != http.StatusNoContent {
			t.Fatalf("send: %d %s", res.status, res.body)
		}
	}
	fourth := o.h.request(http.MethodPost, "/invitations/"+token+"/email-code", "", "")
	if fourth.status != http.StatusTooManyRequests || fourth.header.Get("Retry-After") != "900" || o.h.mail.codeCount() != 3 {
		t.Fatalf("fourth send: %d %s retry %q mails %d", fourth.status, fourth.body, fourth.header.Get("Retry-After"), o.h.mail.codeCount())
	}
	code := o.h.mail.lastCode().Code
	o.h.clock.advance(10 * time.Minute)
	res := o.h.request(http.MethodPost, "/invitations/"+token+"/email-code/confirmation", "", codeBody(code))
	if res.errorCode(t) != "email_code_not_active" {
		t.Errorf("expired code: %d %s", res.status, res.body)
	}
}

func TestAcceptanceLinksNeverTakeTheirHostFromTheRequest(t *testing.T) {
	o := newOnboarding(t)
	req, err := http.NewRequest(http.MethodPost, o.h.server.URL+"/organizations/"+o.organization+"/first-admin-invitation",
		strings.NewReader(`{"email":"`+firstAdminEmail+`"}`))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Host = "evil.example"
	req.Header.Set("Authorization", "Bearer "+o.session)
	req.Header.Set("X-Forwarded-Host", "evil.example")
	res, err := o.h.server.Client().Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	_ = res.Body.Close()

	if res.StatusCode != http.StatusCreated || !strings.HasPrefix(o.h.mail.lastInvitation().Link, testBaseURL+"/invitations/") {
		t.Errorf("status %d, link %s", res.StatusCode, o.h.mail.lastInvitation().Link)
	}
}

func TestAcceptanceAPlatformAdminIsNeverInvitedAsAnOrganizationAdmin(t *testing.T) {
	o := newOnboarding(t)

	res := o.invite(adminEmail)

	if res.status != http.StatusConflict || res.errorCode(t) != "platform_admin_cannot_be_member" ||
		o.h.mail.invitationCount() != 0 {
		t.Fatalf("invite a Platform Admin: %d %s", res.status, res.body)
	}
	var memberships int
	if err := o.h.pool.QueryRow(context.Background(), `SELECT count(*) FROM memberships`).Scan(&memberships); err != nil || memberships != 0 {
		t.Errorf("memberships %d, error %v", memberships, err)
	}
}

func TestAcceptanceOnlyAPlatformAdminCanInvite(t *testing.T) {
	o := newOnboarding(t)
	anonymous := o.h.request(http.MethodPost, "/organizations/"+o.organization+"/first-admin-invitation", "",
		`{"email":"`+firstAdminEmail+`"}`)
	if anonymous.status != http.StatusUnauthorized || o.h.mail.invitationCount() != 0 {
		t.Errorf("anonymous: %d %s", anonymous.status, anonymous.body)
	}
	missing := o.h.request(http.MethodPost, "/organizations/not-an-id/first-admin-invitation", o.session,
		`{"email":"`+firstAdminEmail+`"}`)
	if missing.status != http.StatusNotFound || missing.errorCode(t) != "organization_not_found" {
		t.Errorf("unknown organization: %d %s", missing.status, missing.body)
	}
}

func TestAcceptanceTwentyFailedAttemptsFromOneAddressStopFurtherTries(t *testing.T) {
	o := newOnboarding(t)
	token := o.invitedToken(t)
	for range 20 {
		res := o.h.request(http.MethodGet, "/invitations/"+strings.Repeat("A", 43), "", "")
		if res.status != http.StatusGone {
			t.Fatalf("failed attempt: %d %s", res.status, res.body)
		}
	}

	limited := o.h.request(http.MethodGet, "/invitations/"+token, "", "")

	if limited.status != http.StatusTooManyRequests || limited.header.Get("Retry-After") != "3600" ||
		limited.errorCode(t) != "too_many_attempts" {
		t.Errorf("after 20 failures: %d %s retry %q", limited.status, limited.body, limited.header.Get("Retry-After"))
	}
	o.h.clock.advance(time.Hour + time.Second)
	if res := o.h.request(http.MethodGet, "/invitations/"+token, "", ""); res.status != http.StatusOK {
		t.Errorf("after the window: %d %s", res.status, res.body)
	}
}

package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestAcceptancePasswordMessagesStateOnlyTheMinimumLengthOrThatItIsTooWellKnown(t *testing.T) {
	o := newOnboarding(t)
	token := o.invitedToken(t)
	proof := o.confirmEmail(t, token)
	cases := map[string]struct{ password, code, message string }{
		"short":      {"short", "password_too_short", "The password needs at least 8 characters."},
		"common":     {"password123", "password_too_well_known", "That password is too well known. Choose a different one."},
		"leaked":     {"Iloveyou", "password_too_well_known", "That password is too well known. Choose a different one."},
		"repetitive": {"abababababab", "password_too_well_known", "That password is too well known. Choose a different one."},
	}
	for name, test := range cases {
		res := o.h.request(http.MethodPost, "/invitations/"+token+"/account", proof,
			`{"name":"Ana","job_title":"","password":"`+test.password+`"}`)
		if res.status != http.StatusBadRequest || res.errorCode(t) != test.code || !strings.Contains(string(res.body), test.message) {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	for _, password := range []string{"pässwörd ✓ 日本語 !", "a b c d e f g h"} {
		res := o.h.request(http.MethodPost, "/invitations/"+token+"/account", proof,
			`{"name":"Ana","job_title":"","password":"`+password+`"}`)
		if res.status != http.StatusOK {
			t.Errorf("%q refused: %d %s", password, res.status, res.body)
		}
	}
}

func TestAcceptanceAnOrganizationAdminMustEnrolAnAuthenticatorApp(t *testing.T) {
	o := newOnboarding(t)
	token := o.invitedToken(t)
	proof := o.confirmEmail(t, token)

	early := o.h.request(http.MethodPost, "/invitations/"+token+"/acceptance", proof, codeBody("123456"))
	if early.status != http.StatusConflict || early.errorCode(t) != "account_not_set_up" {
		t.Fatalf("accept before enrolling: %d %s", early.status, early.body)
	}
	secret := o.setUpAccount(t, token, proof)
	wrong := "000000"
	if o.h.code(secret) == wrong {
		wrong = "111111"
	}
	refused := o.h.request(http.MethodPost, "/invitations/"+token+"/acceptance", proof, codeBody(wrong))
	if refused.status != http.StatusUnauthorized || refused.errorCode(t) != "authenticator_code_invalid" {
		t.Errorf("wrong authenticator code: %d %s", refused.status, refused.body)
	}
	if o.organizationStatus(t) != "pending" {
		t.Error("the organization left Pending without an authenticator app")
	}
}

package main

import (
	"net/http"
	"regexp"
	"testing"
)

const newOrganizationBody = `{"name":"Prefeitura de Exemplo","time_zone":"America/Sao_Paulo","contact_email":"Contact@Exemplo.example"}`

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestAcceptancePlatformAdminCreatesAPendingOrganization(t *testing.T) {
	h := newHarness(t)
	session := h.logIn(h.createFirstAdmin())

	res := h.request(http.MethodPost, "/organizations", session, newOrganizationBody)

	if res.status != http.StatusCreated {
		t.Fatalf("status %d: %s", res.status, res.body)
	}
	if got := res.field(t, "status"); got != "pending" {
		t.Errorf("status = %s", got)
	}
	if got := res.field(t, "name"); got != "Prefeitura de Exemplo" {
		t.Errorf("name = %s", got)
	}
	if got := res.field(t, "time_zone"); got != "America/Sao_Paulo" {
		t.Errorf("time zone = %s", got)
	}
	if got := res.field(t, "contact_email"); got != "contact@exemplo.example" {
		t.Errorf("contact email = %s", got)
	}
	if got := res.field(t, "id"); !uuidPattern.MatchString(got) {
		t.Errorf("id %q is not a random identifier", got)
	}
}

package main

import (
	"context"
	"net/http"
	"testing"
)

func (h *harness) createOrganization() (string, string) {
	h.t.Helper()
	session := h.logIn(h.createFirstAdmin())
	res := h.request(http.MethodPost, "/organizations", session, newOrganizationBody)
	if res.status != http.StatusCreated {
		h.t.Fatalf("create organization status %d: %s", res.status, res.body)
	}
	return res.field(h.t, "id"), session
}

func TestIntegrationAuditRecordsCannotBeChangedOrRemoved(t *testing.T) {
	h := newHarness(t)
	h.createOrganization()
	statements := map[string]string{
		"update":   `UPDATE audit_records SET action = action`,
		"delete":   `DELETE FROM audit_records`,
		"truncate": `TRUNCATE audit_records`,
	}
	for name, statement := range statements {
		t.Run(name, func(t *testing.T) {
			if _, err := h.pool.Exec(context.Background(), statement); err == nil {
				t.Errorf("%s succeeded", statement)
			}
			if count := h.countRows("audit_records"); count != 1 {
				t.Errorf("audit records = %d", count)
			}
		})
	}
}

func TestIntegrationOrganizationIdentifierAndContactCannotBeChanged(t *testing.T) {
	h := newHarness(t)
	id, _ := h.createOrganization()
	statements := map[string]string{
		"identifier": `UPDATE organizations SET id = gen_random_uuid()`,
		"contact":    `UPDATE organizations SET contact_email = 'attacker@evil.example'`,
	}
	for name, statement := range statements {
		t.Run(name, func(t *testing.T) {
			if _, err := h.pool.Exec(context.Background(), statement); err == nil {
				t.Errorf("%s succeeded", statement)
			}
		})
	}
	var contact string
	err := h.pool.QueryRow(context.Background(), `SELECT contact_email FROM organizations WHERE id = $1`, id).Scan(&contact)
	if err != nil || contact != "contact@exemplo.example" {
		t.Errorf("contact = %q, error %v", contact, err)
	}
}

func TestIntegrationOtherOrganizationFieldsStillChange(t *testing.T) {
	h := newHarness(t)
	h.createOrganization()

	_, err := h.pool.Exec(context.Background(), `UPDATE organizations SET name = 'Renamed'`)

	if err != nil {
		t.Errorf("rename failed: %v", err)
	}
}

func TestAcceptanceNoOperationChangesAnOrganizationContact(t *testing.T) {
	m := newMember(t)
	member := m.logIn(t).field(t, "session_token")
	body := `{"name":"Prefeitura","time_zone":"UTC","contact_email":"x@y.example"}`

	for _, session := range []string{member, m.platform} {
		for _, method := range []string{http.MethodPut, http.MethodPatch, http.MethodPost, http.MethodDelete} {
			if res := m.h.request(method, organizationURL+m.organization, session, body); res.status < http.StatusBadRequest {
				t.Errorf("%s status %d", method, res.status)
			}
		}
	}
	var contact string
	if err := m.h.pool.QueryRow(context.Background(), `SELECT contact_email FROM organizations WHERE id = $1`,
		m.organization).Scan(&contact); err != nil || contact == "x@y.example" {
		t.Fatalf("contact %q, error %v", contact, err)
	}
}

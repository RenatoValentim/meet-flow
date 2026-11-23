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

func TestAcceptanceNoOperationChangesAnOrganizationAfterCreation(t *testing.T) {
	h := newHarness(t)
	id, session := h.createOrganization()

	for _, method := range []string{http.MethodPut, http.MethodPatch, http.MethodPost, http.MethodDelete} {
		res := h.request(method, "/organizations/"+id, session, `{"contact_email":"x@y.example"}`)
		if res.status != http.StatusNotFound && res.status != http.StatusMethodNotAllowed {
			t.Errorf("%s status %d", method, res.status)
		}
	}
}

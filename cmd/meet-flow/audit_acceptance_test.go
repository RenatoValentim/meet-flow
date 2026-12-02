package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

type auditRecordView struct {
	ID             string    `json:"id"`
	ActorID        string    `json:"actor_id"`
	Action         string    `json:"action"`
	OrganizationID string    `json:"organization_id"`
	OccurredAt     time.Time `json:"occurred_at"`
}

func auditRecords(t *testing.T, res apiResponse) []auditRecordView {
	t.Helper()
	if res.status != http.StatusOK {
		t.Fatalf("audit records status %d: %s", res.status, res.body)
	}
	var envelope struct {
		AuditRecords []auditRecordView `json:"audit_records"`
	}
	if err := json.Unmarshal(res.body, &envelope); err != nil {
		t.Fatalf("decode %s: %v", res.body, err)
	}
	return envelope.AuditRecords
}

func TestAcceptanceCreatingAnOrganizationLeavesAnAuditRecordWithActorAndTime(t *testing.T) {
	h := newHarness(t)
	session := h.logIn(h.createFirstAdmin())
	created := h.request(http.MethodPost, "/organizations", session,
		`{"name":"<script>alert(1)</script>","time_zone":"UTC","contact_email":"c@exemplo.example"}`)
	if created.status != http.StatusCreated {
		t.Fatalf("create status %d: %s", created.status, created.body)
	}
	var actor string
	err := h.pool.QueryRow(context.Background(), `SELECT id::text FROM users WHERE email = $1`, adminEmail).Scan(&actor)
	if err != nil {
		t.Fatalf("read actor: %v", err)
	}

	res := h.request(http.MethodGet, "/platform/audit-records", session, "")

	records := auditRecords(t, res)
	if len(records) != 1 {
		t.Fatalf("records = %+v", records)
	}
	record := records[0]
	if record.Action != "organization_created" || record.ActorID != actor ||
		record.OrganizationID != created.field(t, "id") || !record.OccurredAt.Equal(h.clock.Now()) {
		t.Errorf("record = %+v, want actor %s at %s", record, actor, h.clock.Now())
	}
	if strings.Contains(string(res.body), "script") {
		t.Errorf("user-supplied text reached the audit record: %s", res.body)
	}
}

func TestAcceptanceAPlatformAdminSeesOnlyTheirOwnPlatformActions(t *testing.T) {
	h := newHarness(t)
	first := h.logIn(h.createFirstAdmin())
	second := h.sessionOfUser("second@nicfilms.example", true)
	h.request(http.MethodPost, "/organizations", first, newOrganizationBody)

	own := auditRecords(t, h.request(http.MethodGet, "/platform/audit-records", first, ""))
	other := auditRecords(t, h.request(http.MethodGet, "/platform/audit-records", second, ""))

	if len(own) != 1 || len(other) != 0 {
		t.Errorf("own = %+v, other = %+v", own, other)
	}
}

func TestAcceptanceOnlyAPlatformAdminReadsPlatformAuditRecords(t *testing.T) {
	h := newHarness(t)
	h.createFirstAdmin()

	anonymous := h.request(http.MethodGet, "/platform/audit-records", "", "")
	outsider := h.request(http.MethodGet, "/platform/audit-records", h.sessionOfOrdinaryUser(), "")

	if anonymous.status != http.StatusUnauthorized || outsider.status != http.StatusForbidden {
		t.Errorf("anonymous %d, ordinary user %d", anonymous.status, outsider.status)
	}
}

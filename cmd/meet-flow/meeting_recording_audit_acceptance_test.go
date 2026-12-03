package main

import (
	"net/http"
	"strings"
	"testing"
)

func (s meetingSetting) auditRecordsBody(t *testing.T) apiResponse {
	t.Helper()
	res := s.m.h.request(http.MethodGet, organizationURL+s.m.organization+"/audit-records", s.auditor.session, "")
	if res.status != http.StatusOK {
		t.Fatalf("audit records: %d %s", res.status, res.body)
	}
	return res
}

func TestAcceptanceStartingRecordingLeavesAnAuditRecordWithIdentifiersOnly(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	notice := s.publishOwnNotice(t, "Gravacao")
	s.m.addParticipant(s.collaborator.session, id, `{"name":"`+secretGuestName+`"}`)

	started := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+notice+`"}`)

	if started.status != http.StatusCreated {
		t.Fatalf("start: %d %s", started.status, started.body)
	}
	if got := s.records(t, id, "recording_started"); got != 1 {
		t.Fatalf("%d recording_started records, want 1", got)
	}
	res := s.auditRecordsBody(t)
	var found bool
	for _, record := range auditRecords(t, res) {
		found = found || record.Action == "recording_started" && record.ActorID != "" && !record.OccurredAt.IsZero()
	}
	if !found || !strings.Contains(string(res.body), id) {
		t.Fatalf("the auditor does not see who started which meeting: %s", res.body)
	}
	for _, content := range []string{secretGuestName, "Planejamento", "Gravacao"} {
		if strings.Contains(string(res.body), content) {
			t.Errorf("content %q leaked into the Audit Records: %s", content, res.body)
		}
	}
}

func TestAcceptanceARefusedStartLeavesNoAuditRecord(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	s.publishOwnNotice(t, "Versao 1")
	stale := s.publishOwnNotice(t, "Versao 2")
	s.publishOwnNotice(t, "Versao 3")

	refused := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+stale+`"}`)

	if refused.status != http.StatusConflict || s.records(t, id, "recording_started") != 0 {
		t.Fatalf("start: %d %s, records %d", refused.status, refused.body, s.records(t, id, "recording_started"))
	}
}

func TestAcceptanceAnEditAfterRecordingStartsShowsOnlyTheChangedFieldNames(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	notice := s.publishOwnNotice(t, "Gravacao")
	s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+notice+`"}`)

	s.m.editMeeting(s.manager.session, id, `{"title":"`+secretTitle+`","agenda":"`+secretAgenda+`","confidential":true}`)

	res := s.auditRecordsBody(t)
	if !strings.Contains(string(res.body), `"changed_fields":["title","agenda","confidential"]`) {
		t.Errorf("the edit does not name its changed fields: %s", res.body)
	}
	for _, secret := range []string{secretTitle, secretAgenda} {
		if strings.Contains(string(res.body), secret) {
			t.Errorf("content %q leaked into the Audit Records: %s", secret, res.body)
		}
	}
}

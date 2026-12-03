package main

import (
	"net/http"
	"strings"
	"testing"
)

const (
	meetingCancelled = "meeting_cancelled"
	editDenied       = "edit_denied"
	cancelDenied     = "cancel_denied"
	secretTitle      = "Fusao confidencial"
	secretAgenda     = "Proposta de aquisicao"
)

func (m *member) editMeeting(session, meeting, body string) apiResponse {
	return m.h.request(http.MethodPatch, organizationURL+m.organization+meetingsPath+"/"+meeting, session, body)
}

func (m *member) cancelMeeting(session, meeting string) apiResponse {
	return m.h.request(http.MethodPost, organizationURL+m.organization+meetingsPath+"/"+meeting+"/cancel", session, "")
}

func TestAcceptanceTheOrganizerAndTheDepartmentManagersEditTitleAgendaAndTime(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")

	byOrganizer := s.m.editMeeting(s.collaborator.session, id, `{"title":"Retrospectiva"}`)
	byManager := s.m.editMeeting(s.manager.session, id, `{"agenda":"Vitorias","scheduled_at":"2026-12-11T15:00:00Z"}`)

	if byOrganizer.status != http.StatusOK || byOrganizer.field(t, "title") != "Retrospectiva" ||
		byOrganizer.field(t, "agenda") != "Orçamento de 2027" {
		t.Errorf("organizer edits: %d %s", byOrganizer.status, byOrganizer.body)
	}
	if byManager.status != http.StatusOK || byManager.field(t, "agenda") != "Vitorias" || byManager.field(t, "title") != "Retrospectiva" ||
		byManager.field(t, "scheduled_at") != "2026-12-11T12:00:00-03:00" {
		t.Errorf("manager edits: %d %s", byManager.status, byManager.body)
	}
	if read := s.m.readMeeting(s.reader.session, id); read.field(t, "title") != "Retrospectiva" {
		t.Errorf("the edit was not stored: %s", read.body)
	}
}

func TestAcceptanceAnEditCanClearTheScheduledTimeAndLeavesAbsentFieldsAlone(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.manager.session, s.health, planningMeeting).field(t, "id")

	res := s.m.editMeeting(s.manager.session, id, `{"scheduled_at":null}`)

	if res.status != http.StatusOK || strings.Contains(string(res.body), `"scheduled_at":"`) || res.field(t, "title") != "Planejamento" {
		t.Fatalf("clear the time: %d %s", res.status, res.body)
	}
}

func TestAcceptanceNobodyElseEditsOrCancelsAMeeting(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.manager.session, s.health, planningMeeting).field(t, "id")
	collaborator := s.m.personIn(t, "colega@exemplo.example", s.health, "collaborator")

	for name, session := range map[string]string{"collaborator": collaborator.session, "reader": s.reader.session, "auditor": s.auditor.session} {
		edit := s.m.editMeeting(session, id, `{"title":"Invadido"}`)
		cancel := s.m.cancelMeeting(session, id)
		if edit.status != http.StatusForbidden || edit.errorCode(t) != editDenied || !strings.Contains(string(edit.body), "Meeting Organizer") {
			t.Errorf("%s edits: %d %s", name, edit.status, edit.body)
		}
		if cancel.status != http.StatusForbidden || cancel.errorCode(t) != cancelDenied || !strings.Contains(string(cancel.body), "Meeting Organizer") {
			t.Errorf("%s cancels: %d %s", name, cancel.status, cancel.body)
		}
	}
	missing := s.m.readMeeting(s.admin, "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c")
	for name, session := range map[string]string{"admin without assignment": s.admin, "member of another Department": s.outsider.session, "platform admin": s.m.platform} {
		for _, res := range []apiResponse{s.m.editMeeting(session, id, `{"title":"Invadido"}`), s.m.cancelMeeting(session, id)} {
			if res.status < http.StatusBadRequest || res.status >= http.StatusInternalServerError {
				t.Errorf("%s: %d %s", name, res.status, res.body)
			}
			if name != "platform admin" && (res.status != http.StatusNotFound || string(res.body) != string(missing.body)) {
				t.Errorf("%s: %d %s, want the answer for a meeting that does not exist", name, res.status, res.body)
			}
		}
	}
	if read := s.m.readMeeting(s.manager.session, id); read.field(t, "title") != "Planejamento" || read.field(t, "status") != "scheduled" {
		t.Errorf("a refused change altered the meeting: %s", read.body)
	}
}

func TestAcceptanceAPersonWhoLosesTheirDepartmentAssignmentCanNoLongerEditOrCancel(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	if res := s.m.unassign(s.admin, s.health, s.manager.membership); res.status != http.StatusNoContent {
		t.Fatalf("unassign: %d %s", res.status, res.body)
	}

	edit := s.m.editMeeting(s.manager.session, id, `{"title":"Depois"}`)
	cancel := s.m.cancelMeeting(s.manager.session, id)

	if edit.status != http.StatusNotFound || cancel.status != http.StatusNotFound {
		t.Errorf("after leaving: %d %s, %d %s", edit.status, edit.body, cancel.status, cancel.body)
	}
}

func TestAcceptanceACancelledMeetingStaysReadableAndRefusesEveryChangeSayingItWasCancelled(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")

	cancel := s.m.cancelMeeting(s.manager.session, id)
	read := s.m.readMeeting(s.reader.session, id)
	edit := s.m.editMeeting(s.manager.session, id, `{"title":"Depois"}`)
	again := s.m.cancelMeeting(s.collaborator.session, id)

	if cancel.status != http.StatusOK || cancel.field(t, "status") != "cancelled" {
		t.Fatalf("cancel: %d %s", cancel.status, cancel.body)
	}
	if read.status != http.StatusOK || read.field(t, "status") != "cancelled" || read.field(t, "title") != "Planejamento" {
		t.Errorf("read a cancelled meeting: %d %s", read.status, read.body)
	}
	for _, res := range []apiResponse{edit, again} {
		if res.status != http.StatusConflict || res.errorCode(t) != meetingCancelled || !strings.Contains(string(res.body), "cancelled") {
			t.Errorf("change after cancellation: %d %s", res.status, res.body)
		}
	}
}

func TestAcceptanceChangesAndCancellationsLeaveAuditRecordsWithoutMeetingContent(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.manager.session, s.health, planningMeeting).field(t, "id")
	s.m.editMeeting(s.manager.session, id, `{"title":"`+secretTitle+`","agenda":"`+secretAgenda+`"}`)
	s.m.cancelMeeting(s.manager.session, id)

	res := s.m.h.request(http.MethodGet, organizationURL+s.m.organization+"/audit-records", s.auditor.session, "")

	var changed, cancelled bool
	for _, record := range auditRecords(t, res) {
		switch record.Action {
		case "meeting_changed":
			changed = true
		case "meeting_cancelled":
			cancelled = !record.OccurredAt.IsZero() && record.ActorID != ""
		}
	}
	if !changed || !cancelled {
		t.Fatalf("missing records (changed %v, cancelled %v): %s", changed, cancelled, res.body)
	}
	if !strings.Contains(string(res.body), id) || !strings.Contains(string(res.body), `"changed_fields":["title","agenda"]`) {
		t.Errorf("records lack the meeting identifier or changed field names: %s", res.body)
	}
	for _, secret := range []string{secretTitle, secretAgenda, "Planejamento"} {
		if strings.Contains(string(res.body), secret) {
			t.Errorf("meeting content %q leaked into the Audit Records: %s", secret, res.body)
		}
	}
}

func TestAcceptanceMeetingEditsEnforceTheSameLimitsAndRejectUnknownFields(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.manager.session, s.health, planningMeeting).field(t, "id")
	cases := map[string]struct {
		body string
		want int
		code string
	}{
		"blank title":   {`{"title":"  "}`, http.StatusBadRequest, "invalid_meeting_title"},
		"long agenda":   {`{"agenda":"` + strings.Repeat("a", 10001) + `"}`, http.StatusBadRequest, "invalid_meeting_agenda"},
		"unknown field": {`{"status":"cancelled"}`, http.StatusBadRequest, "invalid_request"},
		"bad time":      {`{"scheduled_at":"amanha"}`, http.StatusBadRequest, "invalid_request"},
		"no change":     {`{}`, http.StatusOK, ""},
	}
	for name, c := range cases {
		res := s.m.editMeeting(s.manager.session, id, c.body)
		if res.status != c.want || c.code != "" && res.errorCode(t) != c.code {
			t.Errorf("%s: %d %.200s", name, res.status, res.body)
		}
	}
}

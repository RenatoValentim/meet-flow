package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestAcceptanceAConfidentialMeetingIsReadOnlyByItsOrganizerAndTheDepartmentManagers(t *testing.T) {
	s := newMeetingSetting(t)
	created := s.m.createMeeting(s.collaborator.session, s.health, `{"title":"Desligamentos","confidential":true}`)
	id := created.field(t, "id")
	missing := s.m.readMeeting(s.admin, "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c")
	colleague := s.m.personIn(t, "colega@exemplo.example", s.health, "collaborator")

	if created.status != http.StatusCreated || !strings.Contains(string(created.body), `"confidential":true`) {
		t.Fatalf("create: %d %s", created.status, created.body)
	}
	for name, session := range map[string]string{"organizer": s.collaborator.session, "manager": s.manager.session} {
		res := s.m.readMeeting(session, id)
		if res.status != http.StatusOK || res.field(t, "title") != "Desligamentos" || !strings.Contains(string(res.body), `"confidential":true`) {
			t.Errorf("%s reads: %d %s", name, res.status, res.body)
		}
	}
	for name, session := range map[string]string{
		"unrelated collaborator": colleague.session, "department reader": s.reader.session,
		"auditor": s.auditor.session, "admin without assignment": s.admin, "other Department": s.outsider.session,
	} {
		res := s.m.readMeeting(session, id)
		if res.status != http.StatusNotFound || res.errorCode(t) != meetingNotFound || string(res.body) != string(missing.body) {
			t.Errorf("%s: %d %s, want the answer for a meeting that does not exist: %s", name, res.status, res.body, missing.body)
		}
	}
}

func TestAcceptanceAMeetingIsNotConfidentialByDefault(t *testing.T) {
	s := newMeetingSetting(t)

	res := s.m.createMeeting(s.manager.session, s.health, planningMeeting)

	if res.status != http.StatusCreated || !strings.Contains(string(res.body), `"confidential":false`) {
		t.Fatalf("create: %d %s", res.status, res.body)
	}
}

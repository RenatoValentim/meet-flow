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

func TestAcceptanceTheOrganizerAndTheDepartmentManagersMakeAMeetingConfidentialAndPublicAgain(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	colleague := s.m.personIn(t, "colega@exemplo.example", s.health, "collaborator")

	hidden := s.m.editMeeting(s.collaborator.session, id, `{"confidential":true}`)
	hiddenFromColleague := s.m.readMeeting(colleague.session, id)
	shown := s.m.editMeeting(s.manager.session, id, `{"confidential":false}`)
	shownToColleague := s.m.readMeeting(colleague.session, id)
	denied := s.m.editMeeting(colleague.session, id, `{"confidential":true}`)

	if hidden.status != http.StatusOK || !strings.Contains(string(hidden.body), `"confidential":true`) ||
		hiddenFromColleague.status != http.StatusNotFound {
		t.Errorf("hide: %d %s, colleague %d", hidden.status, hidden.body, hiddenFromColleague.status)
	}
	if shown.status != http.StatusOK || !strings.Contains(string(shown.body), `"confidential":false`) ||
		shownToColleague.status != http.StatusOK {
		t.Errorf("show: %d %s, colleague %d", shown.status, shown.body, shownToColleague.status)
	}
	if denied.status != http.StatusForbidden || denied.errorCode(t) != editDenied {
		t.Errorf("a colleague changes the flag: %d %s", denied.status, denied.body)
	}
}

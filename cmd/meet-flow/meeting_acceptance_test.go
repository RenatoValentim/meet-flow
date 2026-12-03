package main

import (
	"net/http"
	"strings"
	"testing"
)

const (
	meetingsPath        = "/meetings"
	meetingNotFound     = "meeting_not_found"
	organizationMissing = "organization_not_found"
	planningMeeting     = `{"title":"Planejamento","agenda":"Orçamento de 2027","scheduled_at":"2026-12-10T12:30:00Z"}`
)

type meetingSetting struct {
	departmentSetting
	reader, auditor person
}

func newMeetingSetting(t *testing.T) meetingSetting {
	t.Helper()
	s := meetingSetting{departmentSetting: newDepartmentSetting(t)}
	s.reader = s.m.personIn(t, "leitora@exemplo.example", s.health, "department_reader")
	s.auditor = s.m.personIn(t, "auditora@exemplo.example", "", "")
	if res := s.m.setOrganizationRole(s.admin, s.auditor.membership, "organization_auditor"); res.status != http.StatusOK {
		t.Fatalf("grant auditor: %d %s", res.status, res.body)
	}
	return s
}

func (m *member) createMeeting(session, department, body string) apiResponse {
	return m.h.request(http.MethodPost, organizationURL+m.organization+departmentsPath+"/"+department+meetingsPath, session, body)
}

func (m *member) readMeeting(session, meeting string) apiResponse {
	return m.h.request(http.MethodGet, organizationURL+m.organization+meetingsPath+"/"+meeting, session, "")
}

func TestAcceptanceACollaboratorCreatesAScheduledMeetingShownInTheOrganizationTimeZone(t *testing.T) {
	s := newMeetingSetting(t)

	res := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting)

	if res.status != http.StatusCreated {
		t.Fatalf("create: %d %s", res.status, res.body)
	}
	if res.field(t, "status") != "scheduled" || res.field(t, "title") != "Planejamento" ||
		res.field(t, "agenda") != "Orçamento de 2027" || res.field(t, "department_id") != s.health ||
		res.field(t, "organizer_membership_id") != s.collaborator.membership ||
		res.field(t, "scheduled_at") != "2026-12-10T09:30:00-03:00" || res.field(t, "time_zone") != "America/Sao_Paulo" {
		t.Fatalf("created meeting: %s", res.body)
	}
}

func TestAcceptanceATitleAloneCreatesAMeeting(t *testing.T) {
	s := newMeetingSetting(t)

	res := s.m.createMeeting(s.manager.session, s.health, `{"title":"Alinhamento rápido"}`)

	if res.status != http.StatusCreated || res.field(t, "agenda") != "" || strings.Contains(string(res.body), `"scheduled_at":"`) {
		t.Fatalf("create with only a title: %d %s", res.status, res.body)
	}
}

func TestAcceptanceTheOrganizerTheDepartmentAndTheAuditorReadAMeetingAndNobodyElseKnowsItExists(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	missing := s.m.readMeeting(s.admin, "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c")

	for name, session := range map[string]string{
		"organizer": s.collaborator.session, "manager": s.manager.session, "other manager": s.otherManager.session,
		"reader": s.reader.session, "auditor": s.auditor.session,
	} {
		res := s.m.readMeeting(session, id)
		if res.status != http.StatusOK || res.field(t, "title") != "Planejamento" ||
			res.field(t, "scheduled_at") != "2026-12-10T09:30:00-03:00" {
			t.Errorf("%s reads: %d %s", name, res.status, res.body)
		}
	}
	for name, session := range map[string]string{
		"admin without assignment": s.admin, "other Department": s.outsider.session, "platform admin": s.m.platform,
	} {
		res := s.m.readMeeting(session, id)
		if name == "platform admin" {
			if res.status < http.StatusBadRequest {
				t.Errorf("platform admin reads: %d %s", res.status, res.body)
			}
			continue
		}
		if res.status != http.StatusNotFound || res.errorCode(t) != meetingNotFound || string(res.body) != string(missing.body) {
			t.Errorf("%s: %d %s, want the answer for a meeting that does not exist: %s", name, res.status, res.body, missing.body)
		}
	}
}

func TestAcceptanceOnlyAManagerOrCollaboratorOfAnActiveDepartmentCreatesAMeeting(t *testing.T) {
	s := newMeetingSetting(t)
	if res := s.m.setDepartmentStatus(s.admin, s.educ, "inactive"); res.status != http.StatusOK {
		t.Fatalf("inactivate: %d %s", res.status, res.body)
	}

	cases := map[string]struct {
		session, department string
	}{
		"department reader":         {s.reader.session, s.health},
		"organization auditor":      {s.auditor.session, s.health},
		"admin without assignment":  {s.admin, s.health},
		"manager of another one":    {s.manager.session, s.educ},
		"member of inactive":        {s.outsider.session, s.educ},
		"platform admin":            {s.m.platform, s.health},
		"collaborator elsewhere":    {s.collaborator.session, s.educ},
		"unknown Department":        {s.manager.session, "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c"},
		"Department not identifier": {s.manager.session, "saude"},
	}
	for name, c := range cases {
		res := s.m.createMeeting(c.session, c.department, planningMeeting)
		if res.status < http.StatusBadRequest || res.status >= http.StatusInternalServerError || !strings.Contains(string(res.body), `"message"`) {
			t.Errorf("%s: %d %s, want a refusal with a message", name, res.status, res.body)
		}
	}
	if res := s.m.createMeeting(s.reader.session, s.health, planningMeeting); res.status != http.StatusForbidden || res.errorCode(t) != accessDenied {
		t.Errorf("a Department Reader creating: %d %s", res.status, res.body)
	}
}

func TestAcceptanceAnotherOrganizationCannotReadAMeetingEvenByAlteringIdentifiers(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.manager.session, s.health, planningMeeting).field(t, "id")
	other := s.m.joinAnotherOrganization(t, "Câmara de Exemplo")
	if res := s.m.choose(s.admin, other); res.status != http.StatusOK {
		t.Fatalf("choose the other Organization: %d %s", res.status, res.body)
	}

	inOther := s.m.h.request(http.MethodGet, organizationURL+other+meetingsPath+"/"+id, s.admin, "")
	inFirst := s.m.readMeeting(s.admin, id)
	create := s.m.h.request(http.MethodPost, organizationURL+other+departmentsPath+"/"+s.health+meetingsPath, s.admin, planningMeeting)

	if inOther.status != http.StatusNotFound || inOther.errorCode(t) != meetingNotFound {
		t.Errorf("own Organization, foreign meeting: %d %s", inOther.status, inOther.body)
	}
	if inFirst.status != http.StatusNotFound || inFirst.errorCode(t) != organizationMissing {
		t.Errorf("foreign Organization: %d %s", inFirst.status, inFirst.body)
	}
	if create.status < http.StatusBadRequest || create.status >= http.StatusInternalServerError {
		t.Errorf("creating in a foreign Department: %d %s", create.status, create.body)
	}
}

func TestAcceptanceAPersonWhoLosesTheirDepartmentAssignmentLosesTheMeetings(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.manager.session, s.health, planningMeeting).field(t, "id")
	if res := s.m.unassign(s.admin, s.health, s.collaborator.membership); res.status != http.StatusNoContent {
		t.Fatalf("unassign: %d %s", res.status, res.body)
	}

	read := s.m.readMeeting(s.collaborator.session, id)
	create := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting)

	if read.status != http.StatusNotFound || read.errorCode(t) != meetingNotFound {
		t.Errorf("read after leaving: %d %s", read.status, read.body)
	}
	if create.status != http.StatusForbidden || create.errorCode(t) != accessDenied {
		t.Errorf("create after leaving: %d %s", create.status, create.body)
	}
}

func TestAcceptanceTheOrganizerKeepsReadingTheirMeetingAfterLeavingTheDepartment(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	if res := s.m.unassign(s.admin, s.health, s.collaborator.membership); res.status != http.StatusNoContent {
		t.Fatalf("unassign: %d %s", res.status, res.body)
	}

	if res := s.m.readMeeting(s.collaborator.session, id); res.status != http.StatusOK {
		t.Fatalf("the Meeting Organizer reads: %d %s", res.status, res.body)
	}
}

func TestAcceptanceMeetingSizeLimitsAreEnforcedAndStated(t *testing.T) {
	s := newMeetingSetting(t)
	create := func(body string) apiResponse { return s.m.createMeeting(s.manager.session, s.health, body) }

	cases := map[string]struct {
		res  apiResponse
		want int
		code string
	}{
		"title of 200":      {create(`{"title":"` + strings.Repeat("é", 200) + `"}`), http.StatusCreated, ""},
		"title of 201":      {create(`{"title":"` + strings.Repeat("a", 201) + `"}`), http.StatusBadRequest, "invalid_meeting_title"},
		"blank title":       {create(`{"title":"  "}`), http.StatusBadRequest, "invalid_meeting_title"},
		"no title":          {create(`{"agenda":"x"}`), http.StatusBadRequest, "invalid_meeting_title"},
		"agenda of 10,000":  {create(`{"title":"T","agenda":"` + strings.Repeat("é", 10000) + `"}`), http.StatusCreated, ""},
		"agenda of 10,001":  {create(`{"title":"T","agenda":"` + strings.Repeat("a", 10001) + `"}`), http.StatusBadRequest, "invalid_meeting_agenda"},
		"huge body":         {create(`{"title":"T","agenda":"` + strings.Repeat("a", 100<<10) + `"}`), http.StatusRequestEntityTooLarge, "request_too_large"},
		"unknown field":     {create(`{"title":"T","confidential":true}`), http.StatusBadRequest, "invalid_request"},
		"time without zone": {create(`{"title":"T","scheduled_at":"2026-12-10 09:30"}`), http.StatusBadRequest, "invalid_request"},
	}
	for name, c := range cases {
		if c.res.status != c.want || c.code != "" && c.res.errorCode(t) != c.code {
			t.Errorf("%s: %d %.200s", name, c.res.status, c.res.body)
		}
	}
	if message := create(`{"title":""}`); !strings.Contains(string(message.body), "200") {
		t.Errorf("the title message does not state the limit: %s", message.body)
	}
}

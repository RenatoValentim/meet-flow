package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"
)

type listedMeeting struct {
	ID           string `json:"id"`
	DepartmentID string `json:"department_id"`
}

func (m *member) listMeetings(session, query string) apiResponse {
	return m.h.request(http.MethodGet, organizationURL+m.organization+meetingsPath+query, session, "")
}

func listedIDs(t *testing.T, res apiResponse) []string {
	t.Helper()
	var body struct {
		Meetings []listedMeeting `json:"meetings"`
	}
	if err := json.Unmarshal(res.body, &body); err != nil {
		t.Fatalf("decode list %q: %v", res.body, err)
	}
	ids := make([]string, 0, len(body.Meetings))
	for _, m := range body.Meetings {
		ids = append(ids, m.ID)
	}
	return ids
}

func sameIDs(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestAcceptanceAPersonListsExactlyTheMeetingsTheyCanReadNewestFirstAndFilteredByDepartment(t *testing.T) {
	s := newMeetingSetting(t)
	first := s.m.createMeeting(s.manager.session, s.health, planningMeeting).field(t, "id")
	s.m.h.clock.advance(time.Minute)
	second := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	s.m.h.clock.advance(time.Minute)
	third := s.m.createMeeting(s.outsider.session, s.educ, planningMeeting).field(t, "id")

	cases := map[string]struct {
		session, query string
		want           []string
	}{
		"auditor sees all, newest first": {s.auditor.session, "", []string{third, second, first}},
		"auditor filtered":               {s.auditor.session, "?department=" + url.QueryEscape(s.health), []string{second, first}},
		"reader of the Department":       {s.reader.session, "", []string{second, first}},
		"other Department":               {s.collaborator.session, "?department=" + url.QueryEscape(s.educ), nil},
		"admin without assignment":       {s.admin, "", nil},
		"unknown Department":             {s.auditor.session, "?department=saude", nil},
	}
	for name, c := range cases {
		res := s.m.listMeetings(c.session, c.query)
		if res.status != http.StatusOK || !sameIDs(listedIDs(t, res), c.want...) {
			t.Errorf("%s: %d %s, want %v", name, res.status, res.body, c.want)
		}
		for _, id := range listedIDs(t, res) {
			if read := s.m.readMeeting(c.session, id); read.status != http.StatusOK {
				t.Errorf("%s: listed meeting %s is not readable: %d", name, id, read.status)
			}
		}
	}
}

func TestAcceptanceAnotherOrganizationsMeetingsAreNeverListed(t *testing.T) {
	s := newMeetingSetting(t)
	s.m.createMeeting(s.manager.session, s.health, planningMeeting)
	other := s.m.joinAnotherOrganization(t, "Câmara de Exemplo")
	if res := s.m.choose(s.admin, other); res.status != http.StatusOK {
		t.Fatalf("choose the other Organization: %d %s", res.status, res.body)
	}

	inOther := s.m.h.request(http.MethodGet, organizationURL+other+meetingsPath, s.admin, "")
	inFirst := s.m.listMeetings(s.admin, "")

	if inOther.status != http.StatusOK || len(listedIDs(t, inOther)) != 0 {
		t.Errorf("own Organization: %d %s", inOther.status, inOther.body)
	}
	if inFirst.status != http.StatusNotFound || inFirst.errorCode(t) != organizationMissing {
		t.Errorf("foreign Organization: %d %s", inFirst.status, inFirst.body)
	}
}

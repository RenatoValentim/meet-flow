package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const (
	participantsPath    = "/participants"
	participantNotFound = "participant_not_found"
	participantsDenied  = "participants_denied"
)

func (m *member) addParticipant(session, meeting, body string) apiResponse {
	return m.h.request(http.MethodPost, organizationURL+m.organization+meetingsPath+"/"+meeting+participantsPath, session, body)
}

func (m *member) listParticipants(session, meeting string) apiResponse {
	return m.h.request(http.MethodGet, organizationURL+m.organization+meetingsPath+"/"+meeting+participantsPath, session, "")
}

func (r apiResponse) participantCount(t *testing.T) int {
	t.Helper()
	var listed struct {
		Participants []json.RawMessage `json:"participants"`
	}
	if err := json.Unmarshal(r.body, &listed); err != nil {
		t.Fatalf("decode participants %q: %v", r.body, err)
	}
	return len(listed.Participants)
}

func TestAcceptanceTheOrganizerAddsInternalAndExternalParticipantsAndAnInternalOneFromAnotherDepartmentReads(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	if res := s.m.readMeeting(s.otherManager.session, id); res.status != http.StatusOK {
		t.Fatalf("a Department colleague reads: %d %s", res.status, res.body)
	}
	if res := s.m.readMeeting(s.outsider.session, id); res.status != http.StatusNotFound {
		t.Fatalf("before being added the outsider reads: %d %s", res.status, res.body)
	}

	internal := s.m.addParticipant(s.collaborator.session, id, `{"membership_id":"`+s.outsider.membership+`"}`)
	external := s.m.addParticipant(s.collaborator.session, id, `{"name":"Ana Souza","role":"Auditora externa"}`)
	nameOnly := s.m.addParticipant(s.collaborator.session, id, `{"name":"Bruno"}`)

	if internal.status != http.StatusCreated || internal.field(t, "membership_id") != s.outsider.membership ||
		!strings.Contains(string(internal.body), `"internal":true`) {
		t.Fatalf("internal: %d %s", internal.status, internal.body)
	}
	if external.status != http.StatusCreated || external.field(t, "name") != "Ana Souza" || external.field(t, "role") != "Auditora externa" ||
		!strings.Contains(string(external.body), `"internal":false`) {
		t.Fatalf("external: %d %s", external.status, external.body)
	}
	if nameOnly.status != http.StatusCreated || strings.Contains(string(nameOnly.body), `"role"`) {
		t.Fatalf("external without a role: %d %s", nameOnly.status, nameOnly.body)
	}
	if res := s.m.readMeeting(s.outsider.session, id); res.status != http.StatusOK || res.field(t, "title") != "Planejamento" {
		t.Errorf("the internal participant of another Department reads: %d %s", res.status, res.body)
	}
	if res := s.m.listParticipants(s.outsider.session, id); res.status != http.StatusOK || res.participantCount(t) != 3 ||
		strings.Count(string(res.body), `"name":"`) != 3 {
		t.Errorf("the internal participant lists: %d %s", res.status, res.body)
	}
}

func TestAcceptanceAnInternalParticipantMustBeAnActiveMembershipAndEveryOtherIdentifierLooksUnknown(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	suspended := s.m.personIn(t, "suspensa@exemplo.example", "", "")
	if _, err := s.m.h.pool.Exec(context.Background(), `UPDATE memberships SET status = 'suspended' WHERE id = $1`, suspended.membership); err != nil {
		t.Fatalf("suspend: %v", err)
	}
	unknown := s.m.addParticipant(s.collaborator.session, id, `{"membership_id":"`+uuid.NewString()+`"}`)

	if unknown.status != http.StatusNotFound || unknown.errorCode(t) != participantNotFound {
		t.Fatalf("unknown: %d %s", unknown.status, unknown.body)
	}
	for name, identifier := range map[string]string{"suspended": suspended.membership, "not an identifier": "../etc/passwd"} {
		res := s.m.addParticipant(s.collaborator.session, id, `{"membership_id":"`+identifier+`"}`)
		if res.status != http.StatusNotFound || res.errorCode(t) != participantNotFound || string(res.body) != string(unknown.body) {
			t.Errorf("%s: %d %s, want the answer for an unknown Membership: %s", name, res.status, res.body, unknown.body)
		}
	}
	if res := s.m.listParticipants(s.collaborator.session, id); res.participantCount(t) != 0 {
		t.Errorf("participants were stored: %s", res.body)
	}
}

func TestAcceptanceAnExternalParticipantNeverGetsAccess(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	var before, after int
	count := func(into *int) {
		row := s.m.h.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM users) + (SELECT count(*) FROM memberships)`)
		if err := row.Scan(into); err != nil {
			t.Fatalf("count: %v", err)
		}
	}
	count(&before)

	res := s.m.addParticipant(s.collaborator.session, id, `{"name":"Ana Souza"}`)
	count(&after)

	if res.status != http.StatusCreated || strings.Contains(string(res.body), "membership_id") || before != after {
		t.Fatalf("%d %s, users and memberships went from %d to %d", res.status, res.body, before, after)
	}
}

func TestAcceptanceOnlyTheOrganizerAndTheDepartmentManagersChangeParticipantsAndOnlyReadersListThem(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	missing := s.m.listParticipants(s.admin, "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c")
	body := `{"name":"Ana"}`

	colleague := s.m.personIn(t, "colega@exemplo.example", s.health, "collaborator")
	for name, session := range map[string]string{"collaborator": colleague.session, "reader": s.reader.session, "auditor": s.auditor.session} {
		res := s.m.addParticipant(session, id, body)
		if res.status != http.StatusForbidden || res.errorCode(t) != participantsDenied || !strings.Contains(string(res.body), "Meeting Organizer") {
			t.Errorf("%s adds: %d %s", name, res.status, res.body)
		}
		if res := s.m.listParticipants(session, id); res.status != http.StatusOK {
			t.Errorf("%s lists: %d %s", name, res.status, res.body)
		}
	}
	for name, session := range map[string]string{"admin without assignment": s.admin, "other Department": s.outsider.session} {
		add := s.m.addParticipant(session, id, body)
		list := s.m.listParticipants(session, id)
		if add.status != http.StatusNotFound || list.status != http.StatusNotFound || string(list.body) != string(missing.body) {
			t.Errorf("%s: add %d %s, list %d %s", name, add.status, add.body, list.status, list.body)
		}
	}
}

func TestAcceptanceParticipantsOfAnotherOrganizationsMeetingCannotBeListedOrChanged(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.manager.session, s.health, planningMeeting).field(t, "id")
	s.m.addParticipant(s.manager.session, id, `{"name":"Ana"}`)
	other := s.m.joinAnotherOrganization(t, "Câmara de Exemplo")
	if res := s.m.choose(s.admin, other); res.status != http.StatusOK {
		t.Fatalf("choose the other Organization: %d %s", res.status, res.body)
	}
	url := organizationURL + other + meetingsPath + "/" + id + participantsPath

	list := s.m.h.request(http.MethodGet, url, s.admin, "")
	add := s.m.h.request(http.MethodPost, url, s.admin, `{"name":"Intruso"}`)
	foreign := s.m.listParticipants(s.admin, id)

	for name, res := range map[string]apiResponse{"list": list, "add": add} {
		if res.status != http.StatusNotFound || res.errorCode(t) != meetingNotFound {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if foreign.status != http.StatusNotFound || foreign.errorCode(t) != organizationMissing {
		t.Errorf("foreign Organization: %d %s", foreign.status, foreign.body)
	}
	if res := s.m.listParticipants(s.manager.session, id); res.participantCount(t) != 1 {
		t.Errorf("participants changed: %s", res.body)
	}
}

func TestAcceptanceParticipantSizeLimitsAreEnforcedAndStated(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.manager.session, s.health, planningMeeting).field(t, "id")
	add := func(body string) apiResponse { return s.m.addParticipant(s.manager.session, id, body) }

	cases := map[string]struct {
		res  apiResponse
		want int
		code string
	}{
		"name of 200":   {add(`{"name":"` + strings.Repeat("é", 200) + `","role":"` + strings.Repeat("é", 200) + `"}`), http.StatusCreated, ""},
		"name of 201":   {add(`{"name":"` + strings.Repeat("a", 201) + `"}`), http.StatusBadRequest, "invalid_participant"},
		"role of 201":   {add(`{"name":"Ana","role":"` + strings.Repeat("a", 201) + `"}`), http.StatusBadRequest, "invalid_participant"},
		"nothing":       {add(`{}`), http.StatusBadRequest, "invalid_participant"},
		"both kinds":    {add(`{"name":"Ana","membership_id":"` + s.collaborator.membership + `"}`), http.StatusBadRequest, "invalid_participant"},
		"unknown field": {add(`{"name":"Ana","user":true}`), http.StatusBadRequest, "invalid_request"},
		"huge body":     {add(`{"name":"Ana","role":"` + strings.Repeat("a", 100<<10) + `"}`), http.StatusRequestEntityTooLarge, "request_too_large"},
	}
	for name, c := range cases {
		if c.res.status != c.want || c.code != "" && c.res.errorCode(t) != c.code {
			t.Errorf("%s: %d %.200s", name, c.res.status, c.res.body)
		}
	}
	if message := add(`{}`); !strings.Contains(string(message.body), "200") {
		t.Errorf("the message does not state the limit: %s", message.body)
	}
}

func TestAcceptanceAMeetingHoldsAtMostOneHundredParticipants(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.manager.session, s.health, planningMeeting).field(t, "id")
	for i := 0; i < 100; i++ {
		if res := s.m.addParticipant(s.manager.session, id, `{"name":"Convidado"}`); res.status != http.StatusCreated {
			t.Fatalf("participant %d: %d %s", i, res.status, res.body)
		}
	}

	res := s.m.addParticipant(s.manager.session, id, `{"name":"Um a mais"}`)

	if res.status != http.StatusConflict || res.errorCode(t) != "too_many_participants" || !strings.Contains(string(res.body), "100") {
		t.Fatalf("the 101st: %d %s", res.status, res.body)
	}
}

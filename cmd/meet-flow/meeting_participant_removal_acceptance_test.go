package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const (
	participantNotListed = "participant_not_listed"
	participantRecorded  = "participant_recorded"
	anaBody              = `{"name":"Ana"}`
)

func (m *member) removeParticipant(session, meeting, participant string) apiResponse {
	return m.h.request(http.MethodDelete, organizationURL+m.organization+meetingsPath+"/"+meeting+participantsPath+"/"+participant, session, "")
}

func (s meetingSetting) addedParticipant(t *testing.T, meeting, body string) string {
	t.Helper()
	res := s.m.addParticipant(s.collaborator.session, meeting, body)
	if res.status != http.StatusCreated {
		t.Fatalf("add participant: %d %s", res.status, res.body)
	}
	return res.field(t, "id")
}

func TestAcceptanceTheOrganizerAndTheDepartmentManagersRemoveParticipantsAndItIsFreeBeforeRecording(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	ana := s.addedParticipant(t, id, anaBody)
	bruno := s.addedParticipant(t, id, `{"name":"Bruno"}`)

	byOrganizer := s.m.removeParticipant(s.collaborator.session, id, ana)
	byManager := s.m.removeParticipant(s.manager.session, id, bruno)

	if byOrganizer.status != http.StatusNoContent || byManager.status != http.StatusNoContent {
		t.Fatalf("removals: %d %s, %d %s", byOrganizer.status, byOrganizer.body, byManager.status, byManager.body)
	}
	if left := s.m.listParticipants(s.collaborator.session, id); left.participantCount(t) != 0 {
		t.Errorf("participants left: %s", left.body)
	}
	if got := s.records(t, id, "meeting_changed"); got != 0 {
		t.Errorf("%d Audit Records for removals before recording", got)
	}
}

func TestAcceptanceRemovingAParticipantAfterRecordingStartsLeavesAnAuditRecordWithoutContent(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	ana := s.addedParticipant(t, id, `{"name":"`+secretGuestName+`"}`)
	notice := s.publishOwnNotice(t, "Gravacao")
	s.addedParticipant(t, id, `{"name":"Presente"}`)
	if res := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+notice+`"}`); res.status != http.StatusCreated {
		t.Fatalf("start: %d %s", res.status, res.body)
	}

	removed := s.m.removeParticipant(s.collaborator.session, id, ana)

	if removed.status != http.StatusNoContent || s.records(t, id, "meeting_changed") != 1 {
		t.Fatalf("removal: %d %s, records %d", removed.status, removed.body, s.records(t, id, "meeting_changed"))
	}
	if body := s.auditRecordsBody(t).body; strings.Contains(string(body), secretGuestName) {
		t.Errorf("a participant name leaked into the Audit Records: %s", body)
	}
}

func TestAcceptanceNobodyElseRemovesParticipantsAndTheDenialSaysWhoMay(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	ana := s.addedParticipant(t, id, anaBody)
	colleague := s.m.personIn(t, "colega@exemplo.example", s.health, "collaborator")

	for name, session := range map[string]string{"collaborator": colleague.session, "reader": s.reader.session, "auditor": s.auditor.session} {
		res := s.m.removeParticipant(session, id, ana)
		if res.status != http.StatusForbidden || res.errorCode(t) != participantsDenied || !strings.Contains(string(res.body), "Meeting Organizer") {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	missing := s.m.readMeeting(s.admin, "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c")
	for name, session := range map[string]string{"admin without assignment": s.admin, "other Department": s.outsider.session} {
		if res := s.m.removeParticipant(session, id, ana); res.status != http.StatusNotFound || string(res.body) != string(missing.body) {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if left := s.m.listParticipants(s.collaborator.session, id); left.participantCount(t) != 1 {
		t.Errorf("a refused removal changed the participants: %s", left.body)
	}
}

func TestAcceptanceOnlyAParticipantOfTheMeetingNotMarkedPresentOnAnUncancelledMeetingIsRemoved(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	ana := s.addedParticipant(t, id, anaBody)
	other := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	notice := s.publishOwnNotice(t, "Gravacao")
	if res := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+notice+`","present":["`+ana+`"]}`); res.status != http.StatusCreated {
		t.Fatalf("start: %d %s", res.status, res.body)
	}

	present := s.m.removeParticipant(s.collaborator.session, id, ana)
	unknown := s.m.removeParticipant(s.collaborator.session, id, uuid.NewString())
	malformed := s.m.removeParticipant(s.collaborator.session, id, "x")
	elsewhere := s.m.removeParticipant(s.collaborator.session, other, ana)

	if present.status != http.StatusConflict || present.errorCode(t) != participantRecorded {
		t.Errorf("present: %d %s", present.status, present.body)
	}
	for name, res := range map[string]apiResponse{"unknown": unknown, "malformed": malformed, "another meeting": elsewhere} {
		if res.status != http.StatusNotFound || res.errorCode(t) != participantNotListed {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	s.m.cancelMeeting(s.collaborator.session, other)
	if cancelled := s.m.removeParticipant(s.collaborator.session, other, uuid.NewString()); cancelled.status != http.StatusConflict ||
		cancelled.errorCode(t) != meetingCancelled {
		t.Errorf("cancelled: %d %s", cancelled.status, cancelled.body)
	}
}

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const (
	recordingPath        = "/recording"
	startDenied          = "start_denied"
	meetingNotScheduled  = "meeting_not_scheduled"
	noticeNotConfirmed   = "recording_notice_not_confirmed"
	noticeSuperseded     = "recording_notice_superseded"
	presentNotInMeeting  = "present_not_participant"
	secretGuestName      = "Convidada Secreta"
	countMeetingRecords  = `SELECT count(*) FROM audit_records WHERE meeting_id = $1 AND action = $2`
	selectFieldsAndNames = `SELECT array_to_string(changed_fields, ','), audit_records::text FROM audit_records WHERE meeting_id = $1 AND action = 'meeting_changed'`
)

func (m *member) startRecording(session, meeting, body string) apiResponse {
	return m.h.request(http.MethodPost, organizationURL+m.organization+meetingsPath+"/"+meeting+recordingPath, session, body)
}

func (s meetingSetting) publishOwnNotice(t *testing.T, text string) string {
	t.Helper()
	res := s.m.h.request(http.MethodPost, s.m.noticesPath(), s.admin, `{"text":"`+text+`"}`)
	if res.status != http.StatusCreated {
		t.Fatalf("publish notice: %d %s", res.status, res.body)
	}
	return res.field(t, "id")
}

func (s meetingSetting) participantIDs(t *testing.T, meeting string) []string {
	t.Helper()
	var listed struct {
		Participants []struct {
			ID string `json:"id"`
		} `json:"participants"`
	}
	res := s.m.listParticipants(s.collaborator.session, meeting)
	if err := json.Unmarshal(res.body, &listed); err != nil {
		t.Fatalf("decode participants %q: %v", res.body, err)
	}
	ids := make([]string, 0, len(listed.Participants))
	for _, participant := range listed.Participants {
		ids = append(ids, participant.ID)
	}
	return ids
}

func (s meetingSetting) records(t *testing.T, meeting, action string) int {
	t.Helper()
	var count int
	if err := s.m.h.pool.QueryRow(context.Background(), countMeetingRecords, meeting, action).Scan(&count); err != nil {
		t.Fatalf("count records: %v", err)
	}
	return count
}

func TestAcceptanceTheOrganizerConfirmsTheNoticeMarksWhoIsPresentAndRecordingStarts(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	notice := s.publishOwnNotice(t, "Gravacao para a ata")
	s.m.addParticipant(s.collaborator.session, id, `{"name":"Ana"}`)
	s.m.addParticipant(s.collaborator.session, id, `{"membership_id":"`+s.outsider.membership+`"}`)
	present := s.participantIDs(t, id)[:1]

	res := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+notice+`","present":["`+present[0]+`"]}`)

	if res.status != http.StatusCreated || res.field(t, "status") != "recording" || res.field(t, "meeting_id") != id ||
		res.field(t, "confirmed_by_membership_id") != s.collaborator.membership || !strings.Contains(string(res.body), `"version":1`) ||
		!strings.Contains(string(res.body), notice) || !strings.Contains(string(res.body), present[0]) {
		t.Fatalf("start: %d %s", res.status, res.body)
	}
	if read := s.m.readMeeting(s.collaborator.session, id); read.field(t, "status") != "recording" {
		t.Fatalf("the meeting is not recording: %s", read.body)
	}
}

func TestAcceptanceRecordingDoesNotStartWithoutAConfirmedNoticeInEffectAndNeverStartsTwice(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	stale := s.publishOwnNotice(t, "Versao 1")
	current := s.publishOwnNotice(t, "Versao 2")
	unknown := "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c"

	withoutNotice := s.m.startRecording(s.collaborator.session, id, `{}`)
	superseded := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+stale+`"}`)
	notPresent := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+current+`","present":["`+unknown+`"]}`)

	for name, c := range map[string]struct {
		res    apiResponse
		status int
		code   string
	}{
		"no confirmation":   {withoutNotice, http.StatusBadRequest, noticeNotConfirmed},
		"stale notice":      {superseded, http.StatusConflict, noticeSuperseded},
		"unknown present":   {notPresent, http.StatusBadRequest, presentNotInMeeting},
		"present not an id": {s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+current+`","present":["x"]}`), http.StatusBadRequest, presentNotInMeeting},
	} {
		if c.res.status != c.status || c.res.errorCode(t) != c.code || !strings.Contains(string(c.res.body), `"message"`) {
			t.Errorf("%s: %d %s", name, c.res.status, c.res.body)
		}
	}
	if read := s.m.readMeeting(s.collaborator.session, id); read.field(t, "status") != "scheduled" {
		t.Fatalf("a refused start changed the meeting: %s", read.body)
	}
	first := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+current+`"}`)
	second := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+current+`"}`)
	if first.status != http.StatusCreated || second.status != http.StatusConflict || second.errorCode(t) != meetingNotScheduled {
		t.Fatalf("first %d %s, second %d %s", first.status, first.body, second.status, second.body)
	}
}

func TestAcceptanceWithNoNoticeInEffectRecordingDoesNotStart(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")

	res := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c"}`)

	if res.status != http.StatusNotFound || res.errorCode(t) != noticeNotFound {
		t.Fatalf("start: %d %s", res.status, res.body)
	}
}

func TestAcceptanceOnlyTheOrganizerStillPlacedInTheDepartmentStartsRecording(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	notice := s.publishOwnNotice(t, "Gravacao")
	body := `{"notice_id":"` + notice + `"}`

	for name, session := range map[string]string{"manager": s.manager.session, "reader": s.reader.session, "auditor": s.auditor.session} {
		if res := s.m.startRecording(session, id, body); res.status != http.StatusForbidden || res.errorCode(t) != startDenied {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	missing := s.m.readMeeting(s.admin, "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c")
	for name, session := range map[string]string{"admin without assignment": s.admin, "other Department": s.outsider.session} {
		if res := s.m.startRecording(session, id, body); res.status != http.StatusNotFound || string(res.body) != string(missing.body) {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if res := s.m.startRecording(s.m.platform, id, body); res.status < http.StatusBadRequest {
		t.Errorf("platform admin: %d %s", res.status, res.body)
	}
	if _, err := s.m.h.pool.Exec(context.Background(), `DELETE FROM department_assignments WHERE membership_id = $1`, s.collaborator.membership); err != nil {
		t.Fatalf("remove the assignment: %v", err)
	}
	if res := s.m.startRecording(s.collaborator.session, id, body); res.status != http.StatusForbidden || res.errorCode(t) != startDenied {
		t.Errorf("organizer without an assignment: %d %s", res.status, res.body)
	}
	if read := s.m.readMeeting(s.manager.session, id); read.field(t, "status") != "scheduled" {
		t.Fatalf("a refused start changed the meeting: %s", read.body)
	}
}

func TestAcceptanceEveryChangeAfterRecordingStartsLeavesAnAuditRecordWithoutContent(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	notice := s.publishOwnNotice(t, "Gravacao")
	s.m.addParticipant(s.collaborator.session, id, `{"name":"Antes"}`)
	if before := s.records(t, id, "meeting_changed"); before != 0 {
		t.Fatalf("%d records before the start", before)
	}
	if res := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+notice+`"}`); res.status != http.StatusCreated {
		t.Fatalf("start: %d %s", res.status, res.body)
	}

	added := s.m.addParticipant(s.collaborator.session, id, `{"name":"`+secretGuestName+`"}`)
	byOrganizer := s.m.editMeeting(s.collaborator.session, id, `{"title":"`+secretTitle+`"}`)
	byManager := s.m.editMeeting(s.manager.session, id, `{"agenda":"`+secretAgenda+`"}`)
	cancelled := s.m.cancelMeeting(s.collaborator.session, id)

	if added.status != http.StatusCreated || byOrganizer.status != http.StatusOK || byManager.status != http.StatusOK ||
		byOrganizer.field(t, "status") != "recording" {
		t.Fatalf("changes: %d %d %d", added.status, byOrganizer.status, byManager.status)
	}
	if cancelled.status != http.StatusConflict || cancelled.errorCode(t) != meetingNotScheduled {
		t.Fatalf("cancelling a recording meeting: %d %s", cancelled.status, cancelled.body)
	}
	rows, err := s.m.h.pool.Query(context.Background(), selectFieldsAndNames, id)
	if err != nil {
		t.Fatalf("read records: %v", err)
	}
	defer rows.Close()
	var fields []string
	for rows.Next() {
		var changed, whole string
		if err := rows.Scan(&changed, &whole); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if strings.Contains(whole, secretGuestName) || strings.Contains(whole, secretTitle) || strings.Contains(whole, secretAgenda) {
			t.Errorf("an Audit Record carries content: %s", whole)
		}
		fields = append(fields, changed)
	}
	if strings.Join(slices.Sorted(slices.Values(fields)), "|") != "agenda|participants|title" {
		t.Fatalf("recorded fields %v, want one record each for participants, title, and agenda", fields)
	}
}

func TestAcceptanceAnotherOrganizationCannotStartRecordingOfAMeeting(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	notice := s.publishOwnNotice(t, "Gravacao")
	other := s.m.joinAnotherOrganization(t, "Câmara de Exemplo")
	if res := s.m.choose(s.admin, other); res.status != http.StatusOK {
		t.Fatalf("choose the other Organization: %d %s", res.status, res.body)
	}

	res := s.m.h.request(http.MethodPost, organizationURL+other+meetingsPath+"/"+id+recordingPath, s.admin, `{"notice_id":"`+notice+`"}`)

	if res.status != http.StatusNotFound || res.errorCode(t) != meetingNotFound {
		t.Fatalf("start from another Organization: %d %s", res.status, res.body)
	}
	if read := s.m.readMeeting(s.collaborator.session, id); read.field(t, "status") != "scheduled" {
		t.Fatalf("the meeting changed: %s", read.body)
	}
}

package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	pausePath          = "/pause"
	resumePath         = "/resume"
	pauseDenied        = "pause_denied"
	resumeDenied       = "resume_denied"
	meetingNotRecoding = "meeting_not_recording"
	meetingNotPaused   = "meeting_not_paused"
	selectPauses       = `SELECT paused_at, resumed_at FROM recording_pauses WHERE meeting_id = $1 ORDER BY paused_at`
)

func (m *member) pauseRecording(session, meeting string) apiResponse {
	return m.h.request(http.MethodPost, organizationURL+m.organization+meetingsPath+"/"+meeting+pausePath, session, "")
}

func (m *member) resumeRecording(session, meeting string) apiResponse {
	return m.h.request(http.MethodPost, organizationURL+m.organization+meetingsPath+"/"+meeting+resumePath, session, "")
}

func (s meetingSetting) recordingMeeting(t *testing.T) string {
	t.Helper()
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	notice := s.publishOwnNotice(t, "Gravacao")
	if res := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+notice+`"}`); res.status != http.StatusCreated {
		t.Fatalf("start: %d %s", res.status, res.body)
	}
	return id
}

func TestAcceptanceTheOrganizerPausesAndResumesAndReadersSeeTheStateAndTheTimesAreKept(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.recordingMeeting(t)
	s.m.h.clock.advance(10 * time.Minute)

	paused := s.m.pauseRecording(s.collaborator.session, id)

	if paused.status != http.StatusOK || paused.field(t, "status") != "paused" || paused.field(t, "id") != id {
		t.Fatalf("pause: %d %s", paused.status, paused.body)
	}
	for name, session := range map[string]string{"manager": s.manager.session, "reader": s.reader.session, "auditor": s.auditor.session} {
		if read := s.m.readMeeting(session, id); read.field(t, "status") != "paused" {
			t.Errorf("%s reads %s", name, read.body)
		}
		if !strings.Contains(string(s.m.listMeetings(session, "").body), `"status":"paused"`) {
			t.Errorf("%s does not see Paused in the list", name)
		}
	}
	s.m.h.clock.advance(5 * time.Minute)

	resumed := s.m.resumeRecording(s.collaborator.session, id)

	if resumed.status != http.StatusOK || resumed.field(t, "status") != "recording" {
		t.Fatalf("resume: %d %s", resumed.status, resumed.body)
	}
	var pausedAt time.Time
	var resumedAt *time.Time
	if err := s.m.h.pool.QueryRow(context.Background(), selectPauses, id).Scan(&pausedAt, &resumedAt); err != nil {
		t.Fatalf("read pauses: %v", err)
	}
	if resumedAt == nil || resumedAt.Sub(pausedAt) != 5*time.Minute {
		t.Fatalf("pause %v, resume %v", pausedAt, resumedAt)
	}
	if got := s.records(t, id, "recording_paused") + s.records(t, id, "recording_resumed"); got != 0 {
		t.Fatalf("%d audit records for pause and resume", got)
	}
}

func TestAcceptancePausingWorksOnlyFromRecordingAndResumingOnlyFromPausedAndTheMessageNamesTheState(t *testing.T) {
	s := newMeetingSetting(t)
	scheduled := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	id := s.recordingMeeting(t)

	resumeRecording := s.m.resumeRecording(s.collaborator.session, id)
	pauseScheduled := s.m.pauseRecording(s.collaborator.session, scheduled)
	first := s.m.pauseRecording(s.collaborator.session, id)
	second := s.m.pauseRecording(s.collaborator.session, id)

	if resumeRecording.status != http.StatusConflict || resumeRecording.errorCode(t) != meetingNotPaused ||
		!strings.Contains(string(resumeRecording.body), "recording") {
		t.Errorf("resume while recording: %d %s", resumeRecording.status, resumeRecording.body)
	}
	if pauseScheduled.status != http.StatusConflict || pauseScheduled.errorCode(t) != meetingNotRecoding ||
		!strings.Contains(string(pauseScheduled.body), "scheduled") {
		t.Errorf("pause scheduled: %d %s", pauseScheduled.status, pauseScheduled.body)
	}
	if first.status != http.StatusOK || second.status != http.StatusConflict || second.errorCode(t) != meetingNotRecoding ||
		!strings.Contains(string(second.body), "paused") {
		t.Errorf("second pause: %d %s", second.status, second.body)
	}
}

func TestAcceptanceOnlyTheOrganizerStillPlacedInTheDepartmentPausesAndResumes(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.recordingMeeting(t)
	missing := s.m.readMeeting(s.admin, "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c")

	for name, session := range map[string]string{"manager": s.manager.session, "reader": s.reader.session, "auditor": s.auditor.session} {
		if res := s.m.pauseRecording(session, id); res.status != http.StatusForbidden || res.errorCode(t) != pauseDenied {
			t.Errorf("pause by %s: %d %s", name, res.status, res.body)
		}
	}
	for name, session := range map[string]string{"admin without assignment": s.admin, "other Department": s.outsider.session} {
		if res := s.m.pauseRecording(session, id); res.status != http.StatusNotFound || string(res.body) != string(missing.body) {
			t.Errorf("pause by %s: %d %s", name, res.status, res.body)
		}
	}
	if res := s.m.pauseRecording(s.collaborator.session, id); res.status != http.StatusOK {
		t.Fatalf("pause: %d %s", res.status, res.body)
	}
	for name, session := range map[string]string{"manager": s.manager.session, "reader": s.reader.session, "auditor": s.auditor.session} {
		if res := s.m.resumeRecording(session, id); res.status != http.StatusForbidden || res.errorCode(t) != resumeDenied {
			t.Errorf("resume by %s: %d %s", name, res.status, res.body)
		}
	}
	if _, err := s.m.h.pool.Exec(context.Background(), `DELETE FROM department_assignments WHERE membership_id = $1`, s.collaborator.membership); err != nil {
		t.Fatalf("remove the assignment: %v", err)
	}
	if res := s.m.resumeRecording(s.collaborator.session, id); res.status != http.StatusForbidden || res.errorCode(t) != resumeDenied {
		t.Errorf("resume without an assignment: %d %s", res.status, res.body)
	}
	if read := s.m.readMeeting(s.manager.session, id); read.field(t, "status") != "paused" {
		t.Fatalf("a refused resume changed the meeting: %s", read.body)
	}
}

func TestAcceptanceAPausedMeetingStillTakesEditsWithAnAuditRecordButCannotBeCancelled(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.recordingMeeting(t)
	s.m.pauseRecording(s.collaborator.session, id)

	edited := s.m.editMeeting(s.collaborator.session, id, `{"title":"Novo"}`)
	cancelled := s.m.cancelMeeting(s.collaborator.session, id)

	if edited.status != http.StatusOK || edited.field(t, "status") != "paused" || s.records(t, id, "meeting_changed") != 1 {
		t.Fatalf("edit: %d %s", edited.status, edited.body)
	}
	if cancelled.status != http.StatusConflict || cancelled.errorCode(t) != meetingNotScheduled {
		t.Fatalf("cancel: %d %s", cancelled.status, cancelled.body)
	}
}

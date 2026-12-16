package main

import (
	"net/http"
	"strings"
	"testing"
)

const (
	recordingDevicePath = "/recording-device"
	takeOverDenied      = "take_over_denied"
	takeOverAction      = "recording_taken_over"
)

func (m *member) takeOverRecording(session, meeting string) apiResponse {
	return m.h.request(http.MethodPost, organizationURL+m.organization+meetingsPath+"/"+meeting+recordingDevicePath, session, "")
}

func TestAcceptanceTakingOverARecordingRefusesThePreviousDeviceAndTheNewOneSendsChunks(t *testing.T) {
	s := newAudioSetting(t)
	previous := s.chunk(1, 1, "first audio")
	if res := s.send(previous); res.status != http.StatusCreated && res.status != http.StatusOK {
		t.Fatalf("first chunk: %d %s", res.status, res.body)
	}

	taken := s.m.takeOverRecording(s.collaborator.session, s.meeting)

	newSecret := taken.field(t, "recording_device_secret")
	if taken.status != http.StatusOK || len(newSecret) < 43 || newSecret == s.secret {
		t.Fatalf("takeover: %d %s", taken.status, taken.body)
	}
	refused := s.send(s.chunk(2, 1, "from the dead phone"))
	if refused.status != http.StatusForbidden || refused.errorCode(t) != notRecordingDevice || !strings.Contains(string(refused.body), "another device") {
		t.Fatalf("previous device: %d %s", refused.status, refused.body)
	}
	next := s.chunk(2, 1, "from the new phone")
	next.secret = newSecret
	if res := s.send(next); res.status != http.StatusCreated && res.status != http.StatusOK {
		t.Fatalf("new device: %d %s", res.status, res.body)
	}
}

func TestAcceptanceTakingOverAPausedRecordingLeavesAnAuditRecordWithIdentifiersOnly(t *testing.T) {
	s := newAudioSetting(t)
	if res := s.m.pauseRecording(s.collaborator.session, s.meeting); res.status != http.StatusOK {
		t.Fatalf("pause: %d %s", res.status, res.body)
	}

	taken := s.m.takeOverRecording(s.collaborator.session, s.meeting)

	if taken.status != http.StatusOK || s.records(t, s.meeting, takeOverAction) != 1 {
		t.Fatalf("takeover: %d %s, records %d", taken.status, taken.body, s.records(t, s.meeting, takeOverAction))
	}
	res := s.auditRecordsBody(t)
	if !strings.Contains(string(res.body), takeOverAction) || !strings.Contains(string(res.body), s.meeting) {
		t.Fatalf("the auditor does not see the takeover: %s", res.body)
	}
	for _, content := range []string{taken.field(t, "recording_device_secret"), s.secret, "Planejamento"} {
		if strings.Contains(string(res.body), content) {
			t.Errorf("content %q leaked into the Audit Records: %s", content, res.body)
		}
	}
}

func TestAcceptanceOnlyTheMeetingOrganizerTakesOverARecording(t *testing.T) {
	s := newAudioSetting(t)
	for name, session := range map[string]string{"manager": s.manager.session, "reader": s.reader.session, "auditor": s.auditor.session} {
		res := s.m.takeOverRecording(session, s.meeting)
		if res.status != http.StatusForbidden && res.status != http.StatusNotFound {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
		if strings.Contains(string(res.body), "recording_device_secret") {
			t.Errorf("%s got a secret: %s", name, res.body)
		}
	}
	if s.records(t, s.meeting, takeOverAction) != 0 {
		t.Fatalf("a refused takeover left an Audit Record")
	}
	if res := s.send(s.chunk(1, 1, "still the first device")); res.status != http.StatusCreated && res.status != http.StatusOK {
		t.Fatalf("the first device was refused: %d %s", res.status, res.body)
	}
}

func TestAcceptanceTheManagerOfTheDepartmentIsToldOnlyTheOrganizerTakesOver(t *testing.T) {
	s := newAudioSetting(t)

	res := s.m.takeOverRecording(s.manager.session, s.meeting)

	if res.status != http.StatusForbidden || res.errorCode(t) != takeOverDenied {
		t.Fatalf("manager: %d %s", res.status, res.body)
	}
}

func TestAcceptanceAMeetingThatIsNotRecordingCannotBeTakenOver(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")

	res := s.m.takeOverRecording(s.collaborator.session, id)

	if res.status != http.StatusConflict || res.errorCode(t) != notAcceptingAudio || !strings.Contains(string(res.body), "scheduled") {
		t.Fatalf("takeover: %d %s", res.status, res.body)
	}
}

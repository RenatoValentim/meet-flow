package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

const countSegments = `SELECT count(*) FROM recording_segments WHERE meeting_id = $1`

func (s audioSetting) segments(t *testing.T) int {
	t.Helper()
	var count int
	if err := s.m.h.pool.QueryRow(context.Background(), countSegments, s.meeting).Scan(&count); err != nil {
		t.Fatalf("count segments: %v", err)
	}
	return count
}

func TestAcceptanceAfterFinishingOnlyTheChunksDeclaredMissingAreTakenAndNothingAfterRecorded(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"))
	s.finish(finishBody(declaredSegment{1, 3, 15000}))

	otherSegment := s.send(s.chunkAt(2, 1, 20000, "x"))
	pastTheLast := s.send(s.chunkAt(1, 4, 15000, "y"))
	missing := s.send(s.chunkAt(1, 2, 5000, "b"))
	last := s.send(s.chunkAt(1, 3, 10000, "c"))
	closed := s.send(s.chunkAt(1, 4, 15000, "y"))
	again := s.send(s.chunkAt(1, 3, 10000, "c"))

	for name, res := range map[string]apiResponse{"another segment": otherSegment, "past the declared chunks": pastTheLast, "after Recorded": closed} {
		if res.status != http.StatusConflict || res.errorCode(t) != chunkNotExpected {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if !strings.Contains(string(otherSegment.body), "uploading") || !strings.Contains(string(closed.body), "recorded") {
		t.Errorf("the refusals do not name the state: %s, %s", otherSegment.body, closed.body)
	}
	if missing.status != http.StatusCreated || last.status != http.StatusCreated || again.status != http.StatusOK ||
		s.rows(t) != 3 || len(s.storedFiles(t)) != 3 || s.status(t) != "recorded" {
		t.Fatalf("missing %d, last %d, again %d, rows %d, files %d, status %s", missing.status, last.status, again.status, s.rows(t),
			len(s.storedFiles(t)), s.status(t))
	}
}

func TestAcceptanceFinishingWithSegmentsThatDoNotCoverTheChunksReceivedChangesNothing(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"), s.chunkAt(1, 2, 5000, "b"), s.chunkAt(1, 3, 10000, "c"), s.chunkAt(2, 1, 40000, "d"))
	s.m.h.clock.advance(1)
	s.m.pauseRecording(s.collaborator.session, s.meeting)

	shortSegment := s.finish(finishBody(declaredSegment{1, 2, 15000}, declaredSegment{2, 1, 50000}))
	missingSegment := s.finish(finishBody(declaredSegment{1, 3, 15000}))

	for name, res := range map[string]apiResponse{"too few chunks": shortSegment, "a segment left out": missingSegment} {
		if res.status != http.StatusConflict || res.errorCode(t) != declarationMismatch {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if s.status(t) != "paused" || s.segments(t) != 0 || s.records(t, s.meeting, recordingFinished) != 0 {
		t.Fatalf("status %s, segments %d, audit records %d", s.status(t), s.segments(t), s.records(t, s.meeting, recordingFinished))
	}
	if ok := s.finish(finishBody(declaredSegment{1, 3, 15000}, declaredSegment{2, 1, 50000})); ok.status != http.StatusOK || viewOf(t, ok).Status != "recorded" {
		t.Fatalf("a correct finish after the refusals: %d %s", ok.status, ok.body)
	}
}

func TestAcceptanceTheOrganizerAndTheManagersOfTheDepartmentFinishAndNobodyElse(t *testing.T) {
	s := newAudioSetting(t)
	body := finishBody(declaredSegment{1, 1, 5000})
	missing := s.m.readMeeting(s.admin, "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c")

	for name, session := range map[string]string{"reader": s.reader.session, "auditor": s.auditor.session} {
		if res := s.m.finishRecording(session, s.meeting, body); res.status != http.StatusForbidden || res.errorCode(t) != finishDenied {
			t.Errorf("finish by %s: %d %s", name, res.status, res.body)
		}
	}
	for name, session := range map[string]string{"admin without assignment": s.admin, "other Department": s.outsider.session} {
		if res := s.m.finishRecording(session, s.meeting, body); res.status != http.StatusNotFound || string(res.body) != string(missing.body) {
			t.Errorf("finish by %s: %d %s", name, res.status, res.body)
		}
	}
	if s.status(t) != "recording" || s.segments(t) != 0 {
		t.Fatalf("a refused finish changed the meeting: %s, %d segments", s.status(t), s.segments(t))
	}
	s.waitForTheAudioToEnd(body)
	if res := s.m.finishRecording(s.manager.session, s.meeting, body); res.status != http.StatusOK || viewOf(t, res).Status != "uploading" {
		t.Fatalf("finish by the manager: %d %s", res.status, res.body)
	}
}

func TestAcceptanceAnOrganizerWhoLostTheirDepartmentAssignmentCannotFinish(t *testing.T) {
	s := newAudioSetting(t)
	if res := s.m.unassign(s.admin, s.health, s.collaborator.membership); res.status != http.StatusNoContent {
		t.Fatalf("unassign: %d %s", res.status, res.body)
	}

	res := s.finish(finishBody(declaredSegment{1, 1, 5000}))

	if res.status != http.StatusForbidden || res.errorCode(t) != finishDenied || s.status(t) != "recording" {
		t.Fatalf("finish: %d %s, status %s", res.status, res.body, s.status(t))
	}
}

func TestAcceptanceAnotherOrganizationCannotFinishARecordingEvenByAlteringIdentifiers(t *testing.T) {
	s := newAudioSetting(t)
	other := s.m.joinAnotherOrganization(t, "Câmara de Exemplo")
	if res := s.m.choose(s.admin, other); res.status != http.StatusOK {
		t.Fatalf("choose: %d %s", res.status, res.body)
	}
	foreign := &member{h: s.m.h, organization: other}
	body := finishBody(declaredSegment{1, 1, 5000})

	inOther := foreign.finishRecording(s.admin, s.meeting, body)
	inFirst := s.m.finishRecording(s.admin, s.meeting, body)

	if inOther.status != http.StatusNotFound || inOther.errorCode(t) != meetingNotFound ||
		inFirst.status != http.StatusNotFound || inFirst.errorCode(t) != organizationMissing {
		t.Fatalf("own Organization, foreign meeting: %d %s; foreign Organization: %d %s", inOther.status, inOther.body, inFirst.status, inFirst.body)
	}
	if s.status(t) != "recording" || s.segments(t) != 0 {
		t.Fatalf("status %s, segments %d", s.status(t), s.segments(t))
	}
}

func TestAcceptanceAMeetingThatNeverStartedRecordingCannotBeFinishedAndAnInvalidDeclarationIsRefused(t *testing.T) {
	s := newAudioSetting(t)
	scheduled := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	cases := map[string]string{
		"segment zero":           finishBody(declaredSegment{0, 1, 5000}),
		"no chunks":              finishBody(declaredSegment{1, 0, 5000}),
		"end past the limit":     finishBody(declaredSegment{1, 1, 5400001}),
		"the same segment twice": finishBody(declaredSegment{1, 1, 5000}, declaredSegment{1, 2, 9000}),
	}

	notStarted := s.m.finishRecording(s.collaborator.session, scheduled, finishBody())
	for name, body := range cases {
		if res := s.finish(body); res.status != http.StatusBadRequest || res.errorCode(t) != invalidFinish {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	unknown := s.finish(`{"segments":[],"status":"recorded"}`)

	if notStarted.status != http.StatusConflict || notStarted.errorCode(t) != meetingNotFinishing || !strings.Contains(string(notStarted.body), "scheduled") {
		t.Errorf("scheduled: %d %s", notStarted.status, notStarted.body)
	}
	if unknown.status != http.StatusBadRequest || s.status(t) != "recording" || s.segments(t) != 0 {
		t.Fatalf("unknown field: %d %s, status %s", unknown.status, unknown.body, s.status(t))
	}
}

func TestAcceptanceFinishingLeavesAnAuditRecordWithIdentifiersOnly(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "the secret words said in the room"))

	finished := s.finish(finishBody(declaredSegment{1, 1, 5000}))

	if finished.status != http.StatusOK || s.records(t, s.meeting, recordingFinished) != 1 {
		t.Fatalf("finish: %d %s, records %d", finished.status, finished.body, s.records(t, s.meeting, recordingFinished))
	}
	res := s.auditRecordsBody(t)
	var found bool
	for _, record := range auditRecords(t, res) {
		found = found || record.Action == recordingFinished && record.ActorID != "" && !record.OccurredAt.IsZero()
	}
	if !found || !strings.Contains(string(res.body), s.meeting) {
		t.Fatalf("the auditor does not see who finished which meeting: %s", res.body)
	}
	for _, content := range []string{"secret words", "Planejamento", "Gravacao", "end_offset_ms", "segments"} {
		if strings.Contains(string(res.body), content) {
			t.Errorf("content %q leaked into the Audit Records: %s", content, res.body)
		}
	}
}

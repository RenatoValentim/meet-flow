package main

import (
	"net/http"
	"strings"
	"testing"
)

const (
	discardAudioPath    = "/discard-audio"
	audioDiscarded      = "audio_discarded"
	discardAudioDenied  = "discard_audio_denied"
	audioNotDiscardable = "meeting_audio_not_discardable"
)

func (m *member) discardAudio(session, meeting string) apiResponse {
	return m.h.request(http.MethodPost, organizationURL+m.organization+meetingsPath+"/"+meeting+discardAudioPath, session, `{}`)
}

func (s audioSetting) discard() apiResponse {
	return s.m.discardAudio(s.collaborator.session, s.meeting)
}

func TestAcceptanceDiscardingTheAudioOfARecordedMeetingDeletesEveryChunkAndKeepsTheMeetingReadable(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"), s.chunkAt(1, 2, 5000, "b"), s.chunkAt(2, 1, 40000, "c"))
	s.finish(finishBody(declaredSegment{1, 2, 10000}, declaredSegment{2, 1, 50000}))
	other := s.anotherRecording(t)
	other.sendAll(t, other.chunkAt(1, 1, 0, "z"))

	discarded := s.discard()

	view := viewOf(t, discarded)
	if discarded.status != http.StatusOK || view.Status != "recorded" || view.AudioState == nil || *view.AudioState != "discarded" {
		t.Fatalf("discard: %d %s", discarded.status, discarded.body)
	}
	if len(s.storedFiles(t)) != 1 || s.rows(t) != 3 {
		t.Fatalf("files %d, rows %d: only the other meeting's file must remain", len(s.storedFiles(t)), s.rows(t))
	}
	read := s.read()
	if read.Status != "recorded" || read.AudioState == nil || *read.AudioState != "discarded" || read.Recording == nil || read.Recording.DurationMillis != 20000 {
		t.Fatalf("read %+v", read)
	}
}

func TestAcceptanceDiscardingAgainChangesNothingAndCreatesNoAuditRecord(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"))
	s.finish(finishBody(declaredSegment{1, 1, 5000}))

	first := s.discard()
	again := s.discard()

	if first.status != http.StatusOK || again.status != http.StatusOK || string(again.body) != string(first.body) ||
		s.records(t, s.meeting, audioDiscarded) != 1 {
		t.Fatalf("first %d %s, again %d %s, records %d", first.status, first.body, again.status, again.body, s.records(t, s.meeting, audioDiscarded))
	}
}

func TestAcceptanceDiscardingWhileUploadingDeletesTheChunksAndNoChunkIsAcceptedAfterwards(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"))
	s.finish(finishBody(declaredSegment{1, 3, 15000}))

	discarded := s.discard()
	late := s.send(s.chunkAt(1, 2, 5000, "b"))
	repeated := s.send(s.chunkAt(1, 1, 0, "a"))

	view := viewOf(t, discarded)
	if discarded.status != http.StatusOK || view.AudioState == nil || *view.AudioState != "discarded" || len(s.storedFiles(t)) != 0 {
		t.Fatalf("discard: %d %s, files %d", discarded.status, discarded.body, len(s.storedFiles(t)))
	}
	for name, res := range map[string]apiResponse{"a missing chunk": late, "a chunk sent before": repeated} {
		if res.status != http.StatusConflict || res.errorCode(t) != chunkNotExpected || !strings.Contains(string(res.body), "recorded") {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if len(s.storedFiles(t)) != 0 || s.rows(t) != 1 {
		t.Fatalf("files %d, rows %d", len(s.storedFiles(t)), s.rows(t))
	}
}

func TestAcceptanceOnlyTheMeetingOrganizerDiscardsAndOnlyOnceTheRecordingWasFinished(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"))

	recording := s.discard()
	s.finish(finishBody(declaredSegment{1, 1, 5000}))
	manager := s.m.discardAudio(s.manager.session, s.meeting)
	reader := s.m.discardAudio(s.reader.session, s.meeting)

	if recording.status != http.StatusConflict || recording.errorCode(t) != audioNotDiscardable || !strings.Contains(string(recording.body), "recording") {
		t.Errorf("while recording: %d %s", recording.status, recording.body)
	}
	if manager.status != http.StatusForbidden || manager.errorCode(t) != discardAudioDenied {
		t.Errorf("manager: %d %s", manager.status, manager.body)
	}
	if reader.status != http.StatusForbidden || reader.errorCode(t) != discardAudioDenied {
		t.Errorf("reader: %d %s", reader.status, reader.body)
	}
	if len(s.storedFiles(t)) != 1 || s.records(t, s.meeting, audioDiscarded) != 0 {
		t.Fatalf("a refused discard changed something: files %d, records %d", len(s.storedFiles(t)), s.records(t, s.meeting, audioDiscarded))
	}
}

func TestAcceptanceDiscardingLeavesAnAuditRecordWithIdentifiersOnly(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "the secret words said in the room"))
	s.finish(finishBody(declaredSegment{1, 1, 5000}))

	s.discard()

	res := s.auditRecordsBody(t)
	var found bool
	for _, record := range auditRecords(t, res) {
		found = found || record.Action == audioDiscarded && record.ActorID != "" && !record.OccurredAt.IsZero()
	}
	if !found || !strings.Contains(string(res.body), s.meeting) {
		t.Fatalf("the auditor does not see who discarded which meeting's audio: %s", res.body)
	}
	for _, content := range []string{"secret words", "Planejamento", "Gravacao", "segments"} {
		if strings.Contains(string(res.body), content) {
			t.Errorf("content %q leaked into the Audit Records: %s", content, res.body)
		}
	}
}

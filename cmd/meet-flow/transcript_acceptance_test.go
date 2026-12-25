package main

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

func TestAcceptanceAFinishedRecordingBecomesATranscriptWithNoActionFromAnyone(t *testing.T) {
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)
	waiting := s.transcript(t)

	failures := s.transcribe(t)
	again := s.transcribe(t)

	if len(failures)+len(again) != 0 || len(s.speech.jobs) != 1 || waiting.Status != "in_progress" || len(waiting.Entries) != 0 {
		t.Fatalf("failures %+v %+v, %d jobs, before %+v", failures, again, len(s.speech.jobs), waiting)
	}
	want := transcriptView{Status: "ready", Voices: []voiceView{{Voice: "A"}, {Voice: "B"}}, Entries: []entryView{
		{Kind: "turn", EndMillis: 4000, Turn: turnView{Number: 1, Voice: "A", Text: spokenInTheRoom, Segment: 1}},
		{Kind: "turn", StartMillis: 4000, EndMillis: 10000, Turn: turnView{Number: 2, Voice: "B", Text: answeredInTheRoom, Overlapping: true, Segment: 1, OffsetMillis: 4000}},
		{Kind: "gap", StartMillis: 15000, EndMillis: 40000},
		{Kind: "turn", StartMillis: 41000, EndMillis: 45000, Turn: turnView{Number: 3, Voice: "A", Unintelligible: true, Segment: 2, OffsetMillis: 1000}},
	}}
	for name, session := range map[string]string{
		"organizer": s.collaborator.session, "manager": s.manager.session, "reader": s.reader.session, "auditor": s.auditor.session,
	} {
		want.CanCorrect = name == "organizer" || name == "manager"
		if got := s.transcriptAs(t, session); !reflect.DeepEqual(got, want) {
			t.Errorf("%s reads %+v, want %+v", name, got, want)
		}
	}
	if cache := s.m.transcript(s.collaborator.session, s.meeting).header.Get("Cache-Control"); cache != "private, no-store" {
		t.Errorf("the Transcript may be cached: %q", cache)
	}
}

func TestAcceptanceTheSpeechServiceReceivesTheAudioAndNothingThatTellsWhoseMeetingItIs(t *testing.T) {
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)

	s.transcribe(t)

	job := s.speech.jobs[0]
	if !reflect.DeepEqual(s.speech.heard, []string{"first-second--third", "other segment"}) || job.Language != "pt-BR" || len(job.Segments) != 2 {
		t.Errorf("heard %q as %q", s.speech.heard, job.Language)
	}
	if job.ID == "" || job.ID == s.meeting || job.ID == s.m.organization {
		t.Errorf("job identifier %q", job.ID)
	}
}

func TestAcceptanceTheSpeechServiceIsToldTheLengthTheDeviceDeclaredForEachSegment(t *testing.T) {
	s := newTranscriptSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"), s.chunkAt(1, 2, 5000, "b"), s.chunkAt(2, 1, 20000, "c"))
	s.finish(finishBody(declaredSegment{1, 2, 7000}, declaredSegment{2, 1, 21000}))

	s.transcribe(t)

	segments := s.speech.jobs[0].Segments
	if len(segments) != 2 || segments[0].Length != 7*time.Second || segments[1].Length != time.Second {
		t.Errorf("segments %+v", segments)
	}
}

func TestAcceptanceATranscriptionStartsOnlyWhenTheLastDeclaredChunkArrives(t *testing.T) {
	s := newTranscriptSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"))
	s.finish(finishBody(declaredSegment{1, 2, 10000}))
	s.transcribe(t)
	early, sentEarly := s.transcript(t), len(s.speech.jobs)

	s.sendAll(t, s.chunkAt(1, 2, 5000, "b"))
	s.speech.speech = transcripts.Speech{}
	s.transcribe(t)

	if early.Status != "unavailable" || sentEarly != 0 {
		t.Errorf("transcribed before the audio arrived: %+v, %d jobs", early, sentEarly)
	}
	if got := s.transcript(t); got.Status != "ready" || len(got.Entries) != 0 {
		t.Errorf("a recording with no speech reads %+v", got)
	}
}

func TestAcceptanceARecordingStoppedAutomaticallyIsTranscribed(t *testing.T) {
	s := newTranscriptSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"))
	s.speech.speech = transcripts.Speech{}
	s.m.h.clock.advance(meetings.RecordingLimit)
	if stopped, err := s.m.h.meetings.StopOverdue(t.Context()); stopped != 1 || err != nil {
		t.Fatalf("stopped %d (%v)", stopped, err)
	}

	s.transcribe(t)

	if got := s.transcriptAs(t, s.freshSession(t, s.collaborator.membership)); got.Status != "ready" {
		t.Fatalf("transcript %+v", got)
	}
}

func TestAcceptanceWhoeverMayNotReadTheMeetingGetsTheAnswerForAMeetingThatDoesNotExistWhenAskingForItsTranscript(t *testing.T) {
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)
	s.transcribe(t)
	missing := s.m.transcript(s.manager.session, "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c")
	tag, err := s.m.h.pool.Exec(t.Context(), `UPDATE meetings SET confidential = true WHERE id = $1`, s.meeting)
	requireExecuted(t, tag.RowsAffected(), err)

	for name, session := range map[string]string{
		"department reader": s.reader.session, "auditor": s.auditor.session, "admin without assignment": s.admin, "other Department": s.outsider.session,
	} {
		res := s.m.transcript(session, s.meeting)
		if res.status != http.StatusNotFound || res.errorCode(t) != meetingNotFound || string(res.body) != string(missing.body) {
			t.Errorf("%s: %d %s, want %s", name, res.status, res.body, missing.body)
		}
	}
	if read := s.transcriptAs(t, s.manager.session); read.Status != "ready" {
		t.Errorf("a Department Manager reads %+v", read)
	}
	if res := s.m.transcript("", s.meeting); res.status != http.StatusUnauthorized {
		t.Errorf("unauthenticated: %d %s", res.status, res.body)
	}
}

func TestAcceptanceVoicesTheServiceCouldNotFollowBetweenSegmentsAreShownAsNeedingACheck(t *testing.T) {
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)
	s.speech.speech.SpeakersMatchAcrossSegments = false

	s.transcribe(t)

	got := s.transcript(t)
	if !got.VoicesNeedChecking || len(got.Entries) != 4 || got.Entries[3].Turn.Voice != "C" {
		t.Fatalf("transcript %+v", got)
	}
}

func TestAcceptanceAFailedTranscriptionIsShownAndLogsNothingThatWasSaid(t *testing.T) {
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)
	s.speech.err = transcripts.ServiceError{Code: "quota", Permanent: true}

	failures := s.transcribe(t)

	if got := s.transcript(t); got.Status != "failed" || len(got.Entries) != 0 || len(failures) != 1 {
		t.Fatalf("transcript %+v, failures %+v", got, failures)
	}
}

func TestAcceptanceTheTranscriptStaysReadableAfterTheAudioExpiresOrIsDiscarded(t *testing.T) {
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)
	s.transcribe(t)
	before := s.transcript(t)
	s.m.h.clock.advance(meetings.AudioRetention)

	expired := s.m.h.expireAudio(t)

	if after := s.transcriptAs(t, s.freshSession(t, s.collaborator.membership)); expired.Expired != 1 || !reflect.DeepEqual(after, before) {
		t.Fatalf("expired %d, transcript %+v, want %+v", expired.Expired, after, before)
	}
}

func TestAcceptanceDiscardingTheAudioStopsATranscriptionAndRefusesItsLateResult(t *testing.T) {
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)
	s.speech.during = func() {
		if res := s.m.h.request(http.MethodPost, organizationURL+s.m.organization+meetingsPath+"/"+s.meeting+"/discard-audio", s.collaborator.session, ""); res.status != http.StatusOK {
			t.Errorf("discard: %d %s", res.status, res.body)
		}
	}

	failures := s.transcribe(t)
	s.transcribe(t)

	if got := s.transcript(t); got.Status != "unavailable" || s.storedTurns(t) != 0 || len(failures) != 0 || len(s.speech.jobs) != 1 || s.records(t, s.meeting, transcriptReady) != 0 {
		t.Fatalf("transcript %+v, %d turns, failures %+v, %d jobs", got, s.storedTurns(t), failures, len(s.speech.jobs))
	}
}

func TestAcceptanceWithNoSpeechServiceTheProductWorksAndTheTranscriptIsUnavailable(t *testing.T) {
	s := newAudioSetting(t)
	s.recordTwoSegments(t)

	if got := s.transcript(t); got.Status != "unavailable" || got.Entries == nil {
		t.Fatalf("transcript %+v", got)
	}
}

func TestAcceptanceATranscriptLeavesOneAuditRecordWithIdentifiersOnlyAndIsStoredEncrypted(t *testing.T) {
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)

	s.transcribe(t)

	res := s.auditRecordsBody(t)
	if s.records(t, s.meeting, transcriptReady) != 1 || !strings.Contains(string(res.body), transcriptReady) {
		t.Errorf("audit records: %s", res.body)
	}
	var stored string
	if err := s.m.h.pool.QueryRow(t.Context(), `SELECT string_agg(encode(sealed_text, 'escape'), ' ') FROM transcript_turns`).Scan(&stored); err != nil || stored == "" {
		t.Fatalf("read stored turns: %v", err)
	}
	for place, content := range map[string]string{"audit records": string(res.body), "logs": s.m.h.logs.String(), "database": stored} {
		for _, said := range []string{spokenInTheRoom, answeredInTheRoom, "Planejamento"} {
			if strings.Contains(content, said) {
				t.Errorf("%q leaked into the %s", said, place)
			}
		}
	}
}

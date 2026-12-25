package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

func newFailedTranscriptSetting(t *testing.T) transcriptSetting {
	t.Helper()
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)
	s.failAgain(t)
	return s
}

func (s transcriptSetting) failAgain(t *testing.T) {
	t.Helper()
	s.speech.err = transcripts.ServiceError{Code: "refused", Permanent: true}
	s.transcribe(t)
	s.speech.err = nil
	if got := s.transcriptAs(t, s.manager.session); got.Status != "failed" {
		t.Fatalf("transcript %+v", got)
	}
}

func TestAcceptanceATemporaryFailureIsRetriedFiveTimesAtGrowingIntervalsAcrossRestarts(t *testing.T) {
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)
	s.speech.err = fmt.Errorf("%s: %w", spokenInTheRoom, transcripts.ServiceError{Code: "busy"})

	for i, wait := range []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour} {
		failures := s.transcribe(t)
		s.m.h.clock.advance(wait - time.Second)
		s.transcribe(t)
		if len(failures) != 1 || failures[0].Final || len(s.speech.jobs) != i+1 {
			t.Fatalf("attempt %d: failures %+v, %d jobs", i+1, failures, len(s.speech.jobs))
		}
		s.m.h.clock.advance(time.Second)
	}
	session := s.freshSession(t, s.collaborator.membership)
	waiting := s.transcriptAs(t, session)
	last := s.transcribe(t)
	s.m.h.clock.advance(3 * time.Hour)
	s.transcribe(t)

	if waiting.Status != "in_progress" || len(last) != 1 || !last[0].Final || len(s.speech.jobs) != 5 {
		t.Errorf("waiting %+v, last failures %+v, %d jobs", waiting, last, len(s.speech.jobs))
	}
	if got := s.transcriptAs(t, s.freshSession(t, s.collaborator.membership)); got.Status != "failed" || strings.Contains(last[0].Err.Error(), spokenInTheRoom) {
		t.Errorf("transcript %+v, failure %v", got, last[0].Err)
	}
}

func TestAcceptanceWhoMayEditTheMeetingRetriesAFailedTranscript(t *testing.T) {
	s := newFailedTranscriptSetting(t)

	for name, session := range map[string]string{"reader": s.reader.session, "auditor": s.auditor.session} {
		if got := s.transcriptAs(t, session); got.Status != "failed" || got.CanRetry || got.RetryFrom != nil {
			t.Errorf("%s: %+v", name, got)
		}
		if res := s.m.retryTranscript(session, s.meeting); res.status != http.StatusForbidden || res.errorCode(t) != "edit_denied" {
			t.Errorf("%s retries: %d %s", name, res.status, res.body)
		}
	}
	if res := s.m.retryTranscript(s.outsider.session, s.meeting); res.status != http.StatusNotFound || res.errorCode(t) != meetingNotFound {
		t.Errorf("other Department: %d %s", res.status, res.body)
	}
	if res := s.m.retryTranscript("", s.meeting); res.status != http.StatusUnauthorized {
		t.Errorf("unauthenticated: %d %s", res.status, res.body)
	}
	if manager, organizer := s.transcriptAs(t, s.manager.session), s.transcript(t); !manager.CanRetry || !organizer.CanRetry {
		t.Errorf("manager %+v, organizer %+v", manager, organizer)
	}

	first := s.m.retryTranscript(s.collaborator.session, s.meeting)
	again := s.m.retryTranscript(s.manager.session, s.meeting)
	s.transcribe(t)

	if first.status != http.StatusOK || !strings.Contains(string(first.body), `"in_progress"`) || again.status != http.StatusOK {
		t.Errorf("retry: %d %s, again: %d %s", first.status, first.body, again.status, again.body)
	}
	if got := s.transcript(t); got.Status != "ready" || got.CanRetry || len(s.speech.jobs) != 2 || s.records(t, s.meeting, "transcript_retried") != 1 {
		t.Errorf("transcript %+v after %d jobs", got, len(s.speech.jobs))
	}
}

func TestAcceptanceTheFourthRetryOfADayIsRefusedAndSaysWhenToTryAgain(t *testing.T) {
	s := newFailedTranscriptSetting(t)
	for range 3 {
		if res := s.m.retryTranscript(s.manager.session, s.meeting); res.status != http.StatusOK {
			t.Fatalf("retry: %d %s", res.status, res.body)
		}
		s.failAgain(t)
	}
	from := s.m.h.clock.Now().Add(24 * time.Hour)

	refused := s.m.retryTranscript(s.manager.session, s.meeting)
	shown := s.transcriptAs(t, s.manager.session)
	s.m.h.clock.advance(24 * time.Hour)
	later := s.m.retryTranscript(s.freshSession(t, s.manager.membership), s.meeting)

	if refused.status != http.StatusTooManyRequests || refused.errorCode(t) != "transcript_retry_limit" || refused.header.Get("Retry-After") != "86400" ||
		!strings.Contains(string(refused.body), "24 hour(s)") {
		t.Errorf("fourth retry: %d %s after %q", refused.status, refused.body, refused.header.Get("Retry-After"))
	}
	if shown.CanRetry || shown.RetryFrom == nil || !shown.RetryFrom.Equal(from) || later.status != http.StatusOK {
		t.Errorf("shown %+v, a day later %d %s", shown, later.status, later.body)
	}
}

func TestAcceptanceARetryIsNotOfferedOnceTheAudioExpired(t *testing.T) {
	s := newFailedTranscriptSetting(t)
	s.m.h.clock.advance(meetings.AudioRetention)
	s.m.h.expireAudio(t)
	session := s.freshSession(t, s.collaborator.membership)

	shown, refused := s.transcriptAs(t, session), s.m.retryTranscript(session, s.meeting)

	if shown.Status != "failed" || shown.CanRetry || refused.status != http.StatusGone || refused.errorCode(t) != "audio_expired" {
		t.Errorf("shown %+v, retry %d %s", shown, refused.status, refused.body)
	}
}

func TestAcceptanceWithTranscriptionTurnedOffARetryIsRefusedWithTheNextStep(t *testing.T) {
	s := newFailedTranscriptSetting(t)
	s.m.h.deps.speech = nil
	s.m.h.serve(t.Context())

	if res := s.m.retryTranscript(s.collaborator.session, s.meeting); res.status != http.StatusConflict || res.errorCode(t) != "transcription_off" {
		t.Errorf("retry: %d %s", res.status, res.body)
	}
	if shown := s.transcript(t); shown.CanRetry {
		t.Errorf("a retry is offered: %+v", shown)
	}
}

func TestAcceptanceTheMeetingIsReadAndHeardWhileTheSpeechServiceHangsAndAfterItFails(t *testing.T) {
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)
	use := func() {
		if heard := s.m.listen(s.reader.session, s.meeting, "1"); heard.status != http.StatusOK {
			t.Errorf("listen: %d %s", heard.status, heard.body)
		}
		if created := s.m.createMeeting(s.collaborator.session, s.health, `{"title":"Outra"}`); created.status != http.StatusCreated {
			t.Errorf("create: %d %s", created.status, created.body)
		}
	}
	s.speech.during = use
	s.speech.err = transcripts.ServiceError{Code: "unavailable"}

	s.transcribe(t)
	use()

	if got := s.transcript(t); got.Status != "in_progress" {
		t.Errorf("transcript %+v", got)
	}
}

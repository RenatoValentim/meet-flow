package transcripts_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

func TestComponentATemporaryFailureIsPutOffLongerEachTimeAndTheFifthIsFinal(t *testing.T) {
	for attempt, wait := range map[int]time.Duration{
		1: time.Minute, 2: 5 * time.Minute, 3: 30 * time.Minute, 4: 2 * time.Hour, 5: 0,
	} {
		s := newRunSetting(t, refused(transcripts.ServiceError{Code: "busy"}))
		s.jobs.attempt = attempt

		failures := s.run(context.Background(), t)

		if len(failures) != 1 || failures[0].Final != (wait == 0) || len(s.speech.jobs) != 1 || len(s.jobs.released) != 0 {
			t.Fatalf("attempt %d: failures %+v, jobs %+v", attempt, failures, s.jobs)
		}
		if wait == 0 {
			if len(s.jobs.failed) != 1 || s.jobs.failed[0].Job != s.jobs.claimed[0].Job || len(s.jobs.postponed) != 0 {
				t.Errorf("attempt %d: jobs %+v", attempt, s.jobs)
			}
			continue
		}
		if len(s.jobs.failed) != 0 || len(s.jobs.postponed) != 1 || !s.jobs.postponed[0].Equal(fakeClock{}.Now().Add(wait)) {
			t.Errorf("attempt %d: jobs %+v, want a wait of %v", attempt, s.jobs, wait)
		}
	}
}

func TestComponentAPermanentFailureStopsAtOnce(t *testing.T) {
	service := newRunSetting(t, refused(fmt.Errorf("answer: %w", transcripts.ServiceError{Code: "refused", Permanent: true})))
	malformed := newRunSetting(t, said(transcripts.SpokenTurn{Segment: 9}))
	expired, discarded, missing := newRunSetting(t, said()), newRunSetting(t, said()), newRunSetting(t, said())
	expired.service.Recordings = fakeRecordings{err: meetings.ErrAudioExpired}
	discarded.service.Recordings = fakeRecordings{err: meetings.ErrAudioDiscarded}
	missing.service.Recordings = fakeRecordings{err: meetings.ErrMeetingNotFound}
	for name, s := range map[string]runSetting{
		"service": service, "malformed": malformed, "expired": expired, "discarded": discarded, "missing": missing,
	} {
		failures := s.run(context.Background(), t)

		if len(failures) != 1 || !failures[0].Final || len(s.jobs.failed) != 1 || len(s.jobs.postponed) != 0 {
			t.Errorf("%s: failures %+v, jobs %+v", name, failures, s.jobs)
		}
	}
}

func TestComponentARecordingThatCannotBeReadForNowIsTriedAgain(t *testing.T) {
	s := newRunSetting(t, said())
	s.service.Recordings = fakeRecordings{err: errors.New("disk busy")}

	failures := s.run(context.Background(), t)

	if len(failures) != 1 || failures[0].Final || len(s.jobs.postponed) != 1 || len(s.speech.jobs) != 0 {
		t.Fatalf("failures %+v, jobs %+v", failures, s.jobs)
	}
}

func TestComponentAJobThatNeverEndedFiveTimesIsNotSentAgain(t *testing.T) {
	s := newRunSetting(t, said())
	s.jobs.attempt = transcripts.MaxAttempts + 1

	failures := s.run(context.Background(), t)

	if len(failures) != 1 || !failures[0].Final || !errors.Is(failures[0].Err, transcripts.ErrAttemptsUsedUp) || len(s.speech.jobs) != 0 || len(s.jobs.failed) != 1 {
		t.Fatalf("failures %+v, sent %d", failures, len(s.speech.jobs))
	}
}

func TestComponentAFailureNamesTheMeetingAndNeverCarriesWhatWasSaid(t *testing.T) {
	for want, err := range map[string]error{
		"busy":       fmt.Errorf("segredo da reuniao: %w", transcripts.ServiceError{Code: "busy"}),
		"timeout":    fmt.Errorf("segredo da reuniao: %w", context.DeadlineExceeded),
		"unexpected": errors.New("segredo da reuniao"),
	} {
		s := newRunSetting(t, refused(err))

		failures := s.run(context.Background(), t)

		if len(failures) != 1 || failures[0].Meeting != "meeting" || len(s.jobs.postponed) != 1 {
			t.Fatalf("%s: failures %+v", want, failures)
		}
		if said := failures[0].Err.Error(); !strings.Contains(said, want) || strings.Contains(said, "segredo") {
			t.Errorf("failure says %q, want %q", said, want)
		}
	}
}

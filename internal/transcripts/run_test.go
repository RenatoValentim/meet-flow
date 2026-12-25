package transcripts_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

func TestComponentAWaitingTranscriptIsStoredSealedInTimeOrderWithVoicesNamedAsTheyAreHeard(t *testing.T) {
	s := newRunSetting(t, said(
		transcripts.SpokenTurn{Segment: 2, Start: 2 * time.Second, End: 5 * time.Second, Speaker: "x", Text: "volta"},
		transcripts.SpokenTurn{Segment: 1, Start: 10 * time.Second, End: 20 * time.Second, Speaker: "y", Text: "resposta", Overlapping: true},
		transcripts.SpokenTurn{Segment: 1, Start: 0, End: 10 * time.Second, Speaker: "x", Unintelligible: true},
	))

	failures := s.run(context.Background(), t)

	if len(failures) != 0 || len(s.jobs.completed) != 1 {
		t.Fatalf("failures %+v, completed %+v", failures, s.jobs.completed)
	}
	got := s.jobs.completed[0]
	want := []transcripts.SealedTurn{
		{Turn: transcripts.Turn{End: 10 * time.Second, Audio: at(1, 0), Voice: 1, Unintelligible: true}, SealedText: []byte("organization/meeting/turn/1|")},
		{Turn: transcripts.Turn{Start: 10 * time.Second, End: 20 * time.Second, Audio: at(1, 10*time.Second), Voice: 2, Overlapping: true}, SealedText: []byte("organization/meeting/turn/2|resposta")},
		{Turn: transcripts.Turn{Start: 62 * time.Second, End: 65 * time.Second, Audio: at(2, 2*time.Second), Voice: 1}, SealedText: []byte("organization/meeting/turn/3|volta")},
	}
	if fmt.Sprint(got.Turns) != fmt.Sprint(want) || got.VoicesNeedChecking {
		t.Errorf("turns %+v, want %+v", got.Turns, want)
	}
	record := got.Record
	if record.ID == "" || record.Actor != "" || record.Action != audit.ActionTranscriptReady || record.MeetingID != "meeting" ||
		record.OrganizationID != "organization" || !record.OccurredAt.Equal(fakeClock{}.Now()) || !got.At.Equal(record.OccurredAt) {
		t.Errorf("record %+v at %v", record, got.At)
	}
}

func TestComponentTheServiceReceivesOnlyTheAudioTheLanguageAndARandomIdentifier(t *testing.T) {
	s := newRunSetting(t, said())

	s.run(context.Background(), t)
	s.run(context.Background(), t)

	first, second := s.speech.jobs[0], s.speech.jobs[1]
	if first.Language != "pt-BR" || len(first.ID) != 36 || first.ID == second.ID || first.ID != s.jobs.claimed[0].Job || strings.Contains(first.ID, "meeting") {
		t.Errorf("jobs %q and %q in %q", first.ID, second.ID, first.Language)
	}
	for i, want := range []transcripts.JobAudio{
		{Number: 1, MediaType: "audio/webm", Length: 30 * time.Second}, {Number: 2, MediaType: "audio/mp4", Length: 30 * time.Second},
	} {
		got := first.Segments[i]
		if got.Number != want.Number || got.MediaType != want.MediaType || got.Length != want.Length || got.Audio == nil {
			t.Errorf("segment %+v, want %+v", got, want)
		}
	}
}

func TestComponentSpeakersTheServiceDoesNotFollowAcrossSegmentsAreDifferentVoicesToCheck(t *testing.T) {
	turns := []transcripts.SpokenTurn{{Segment: 1, End: time.Second, Speaker: "x"}, {Segment: 2, End: time.Second, Speaker: "x"}}
	for name, c := range map[string]struct {
		speech transcripts.Speech
		second transcripts.Voice
		check  bool
	}{
		"not followed":         {transcripts.Speech{Turns: turns}, 2, true},
		"followed":             {transcripts.Speech{Turns: turns, SpeakersMatchAcrossSegments: true}, 1, false},
		"one segment only":     {transcripts.Speech{Turns: []transcripts.SpokenTurn{turns[0], turns[0]}}, 1, false},
		"nothing said, no one": {transcripts.Speech{}, 0, false},
	} {
		s := newRunSetting(t, func(context.Context) (transcripts.Speech, error) { return c.speech, nil })

		s.run(context.Background(), t)

		got := s.jobs.completed[0]
		if got.VoicesNeedChecking != c.check || (len(got.Turns) > 1 && got.Turns[1].Voice != c.second) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestComponentATranscriptAnotherJobHoldsIsNeverSent(t *testing.T) {
	s := newRunSetting(t, said())
	s.jobs.taken = true

	failures := s.run(context.Background(), t)

	if len(failures) != 0 || len(s.speech.jobs) != 0 || len(s.jobs.failed) != 0 || len(s.jobs.completed) != 0 {
		t.Fatalf("failures %+v, sent %d", failures, len(s.speech.jobs))
	}
}

func TestComponentAClaimOutlivesTheTimeTheServiceMayTake(t *testing.T) {
	s := newRunSetting(t, func(ctx context.Context) (transcripts.Speech, error) {
		deadline, limited := ctx.Deadline()
		if !limited || time.Until(deadline) > transcripts.JobLimit {
			t.Errorf("the service may run until %v (%v)", deadline, limited)
		}
		return transcripts.Speech{}, nil
	})

	s.run(context.Background(), t)

	if claim := s.jobs.claimed[0]; !claim.At.Equal(fakeClock{}.Now()) || claim.Until.Sub(claim.At) != transcripts.JobLimit+5*time.Minute {
		t.Fatalf("claim %+v", claim)
	}
}

func TestComponentAFailureOfTheServiceFailsTheTranscriptAndNeverCarriesWhatWasSaid(t *testing.T) {
	for want, err := range map[string]error{
		"busy":       fmt.Errorf("segredo da reuniao: %w", transcripts.ServiceError{Code: "busy"}),
		"timeout":    fmt.Errorf("segredo da reuniao: %w", context.DeadlineExceeded),
		"unexpected": errors.New("segredo da reuniao"),
	} {
		s := newRunSetting(t, refused(err))

		failures := s.run(context.Background(), t)

		if len(failures) != 1 || len(s.jobs.failed) != 1 || s.jobs.failed[0].Job != s.jobs.claimed[0].Job || failures[0].Meeting != "meeting" {
			t.Fatalf("%s: failures %+v, failed %+v", want, failures, s.jobs.failed)
		}
		if said := failures[0].Err.Error(); !strings.Contains(said, want) || strings.Contains(said, "segredo") {
			t.Errorf("failure says %q, want %q", said, want)
		}
	}
}

func TestComponentSpeechThatDoesNotFitTheAudioFailsTheTranscript(t *testing.T) {
	for name, turn := range map[string]transcripts.SpokenTurn{
		"unknown segment": {Segment: 3, End: time.Second}, "before the start": {Segment: 1, Start: -time.Second},
		"ends before it starts": {Segment: 1, Start: 2 * time.Second, End: time.Second},
	} {
		s := newRunSetting(t, said(turn))

		failures := s.run(context.Background(), t)

		if len(failures) != 1 || !errors.Is(failures[0].Err, transcripts.ErrMalformedSpeech) || len(s.jobs.completed) != 0 || len(s.jobs.failed) != 1 {
			t.Errorf("%s: failures %+v", name, failures)
		}
	}
}

func TestComponentARecordingThatCannotBeReadFailsTheTranscriptAndSendsNothing(t *testing.T) {
	s := newRunSetting(t, said())
	s.service.Recordings = fakeRecordings{err: meetings.ErrAudioExpired}

	failures := s.run(context.Background(), t)

	if len(failures) != 1 || !errors.Is(failures[0].Err, meetings.ErrAudioExpired) || len(s.speech.jobs) != 0 || len(s.jobs.failed) != 1 {
		t.Fatalf("failures %+v, sent %d", failures, len(s.speech.jobs))
	}
}

func TestComponentStoppingThePlatformGivesTheRunningJobBackAndStartsNoOther(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	s := newRunSetting(t, func(running context.Context) (transcripts.Speech, error) {
		stop()
		<-running.Done()
		return transcripts.Speech{}, running.Err()
	})
	s.jobs.waiting = append(s.jobs.waiting, transcripts.Waiting{Organization: organization, Meeting: "next"})

	failures := s.run(ctx, t)

	if len(failures) != 0 || len(s.jobs.claimed) != 1 || len(s.jobs.released) != 1 || len(s.jobs.failed) != 0 || s.jobs.settledLate {
		t.Fatalf("failures %+v, jobs %+v", failures, s.jobs)
	}
}

func TestComponentATranscriptThatCannotBeStoredIsLeftForAnotherJob(t *testing.T) {
	s := newRunSetting(t, said())
	s.jobs.completeErr = errors.New("database down")

	failures := s.run(context.Background(), t)

	if len(failures) != 1 || !errors.Is(failures[0].Err, s.jobs.completeErr) || len(s.jobs.released) != 1 || len(s.jobs.failed) != 0 {
		t.Fatalf("failures %+v, jobs %+v", failures, s.jobs)
	}
}

func TestComponentOneFailureNeverStopsTheOtherTranscripts(t *testing.T) {
	calls := 0
	s := newRunSetting(t, func(context.Context) (transcripts.Speech, error) {
		calls++
		if calls == 1 {
			return transcripts.Speech{}, transcripts.ServiceError{Code: "busy"}
		}
		return transcripts.Speech{}, nil
	})
	s.jobs.waiting = append(s.jobs.waiting, transcripts.Waiting{Organization: "other", Meeting: "next"})

	failures := s.run(context.Background(), t)

	if len(failures) != 1 || len(s.jobs.completed) != 1 || s.jobs.completed[0].Claim.Meeting != "next" {
		t.Fatalf("failures %+v, completed %+v", failures, s.jobs.completed)
	}
}

func TestComponentWaitingTranscriptsThatCannotBeListedAreReported(t *testing.T) {
	s := newRunSetting(t, said())
	s.jobs.listErr = errors.New("database down")

	if _, err := s.service.TranscribeWaiting(context.Background()); !errors.Is(err, s.jobs.listErr) {
		t.Fatalf("error %v", err)
	}
}

func TestComponentTextThatCannotBeSealedIsNeverStored(t *testing.T) {
	s := newRunSetting(t, said(transcripts.SpokenTurn{Segment: 1, End: time.Second, Text: "a"}))
	s.service.Sealer = fakeSealer{err: errors.New("no randomness")}

	if failures := s.run(context.Background(), t); len(failures) != 1 || len(s.jobs.completed) != 0 || len(s.jobs.failed) != 1 {
		t.Fatalf("failures %+v, completed %+v", failures, s.jobs.completed)
	}
}

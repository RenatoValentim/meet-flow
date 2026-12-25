package transcripts_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const organization = organizations.ID("organization")

type fakeClock struct{}

func (fakeClock) Now() time.Time { return time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC) }

type fakeSealer struct{ err error }

func (f fakeSealer) Seal(plaintext, owner []byte) ([]byte, error) {
	return append(append(bytes.Clone(owner), '|'), plaintext...), f.err
}

func (f fakeSealer) Open(sealed, owner []byte) ([]byte, error) {
	text, ours := bytes.CutPrefix(sealed, append(bytes.Clone(owner), '|'))
	if !ours {
		return nil, errors.New("cannot open")
	}
	return text, nil
}

type fakeRecordings struct {
	segments []meetings.RecordedSegment
	err      error
}

func (f fakeRecordings) RecordedSegments(context.Context, organizations.ID, meetings.MeetingID) ([]meetings.RecordedSegment, error) {
	return f.segments, f.err
}

type fakeSpeech struct {
	jobs   []transcripts.Job
	answer func(ctx context.Context) (transcripts.Speech, error)
}

func (f *fakeSpeech) Transcribe(ctx context.Context, job transcripts.Job) (transcripts.Speech, error) {
	f.jobs = append(f.jobs, job)
	return f.answer(ctx)
}

type fakeJobs struct {
	waiting     []transcripts.Waiting
	listErr     error
	attempt     int
	taken       bool
	completeErr error
	claimed     []transcripts.Claim
	released    []transcripts.Claim
	failed      []transcripts.Claim
	postponed   []time.Time
	completed   []transcripts.Completion
	settledLate bool
}

func (f *fakeJobs) WaitingTranscripts(context.Context, time.Time) ([]transcripts.Waiting, error) {
	return f.waiting, f.listErr
}

func (f *fakeJobs) ClaimTranscript(_ context.Context, claim transcripts.Claim) (int, error) {
	f.claimed = append(f.claimed, claim)
	if f.taken {
		return 0, nil
	}
	return max(f.attempt, 1), nil
}

func (f *fakeJobs) PostponeTranscript(_ context.Context, _ transcripts.Claim, until time.Time) error {
	f.postponed = append(f.postponed, until)
	return nil
}

func (f *fakeJobs) ReleaseTranscript(ctx context.Context, claim transcripts.Claim) error {
	f.released = append(f.released, claim)
	f.settledLate = f.settledLate || ctx.Err() != nil
	return nil
}

func (f *fakeJobs) FailTranscript(ctx context.Context, claim transcripts.Claim) error {
	f.failed = append(f.failed, claim)
	f.settledLate = f.settledLate || ctx.Err() != nil
	return nil
}

func (f *fakeJobs) CompleteTranscript(_ context.Context, completion transcripts.Completion) (bool, error) {
	if f.completeErr != nil {
		return false, f.completeErr
	}
	f.completed = append(f.completed, completion)
	return true, nil
}

func at(segment int, offset time.Duration) transcripts.AudioPosition {
	return transcripts.AudioPosition{Segment: segment, Offset: offset}
}

type runSetting struct {
	service *transcripts.Service
	jobs    *fakeJobs
	speech  *fakeSpeech
}

func said(turns ...transcripts.SpokenTurn) func(context.Context) (transcripts.Speech, error) {
	return func(context.Context) (transcripts.Speech, error) {
		return transcripts.Speech{Turns: turns, SpeakersMatchAcrossSegments: true}, nil
	}
}

func refused(err error) func(context.Context) (transcripts.Speech, error) {
	return func(context.Context) (transcripts.Speech, error) { return transcripts.Speech{}, err }
}

func newRunSetting(t *testing.T, answer func(context.Context) (transcripts.Speech, error)) runSetting {
	t.Helper()
	s := runSetting{
		jobs: &fakeJobs{waiting: []transcripts.Waiting{{Organization: organization, Meeting: "meeting"}}}, speech: &fakeSpeech{answer: answer},
	}
	s.service = transcripts.NewService(transcripts.Dependencies{
		Clock: fakeClock{}, Randomness: rand.Reader, Speech: s.speech, Jobs: s.jobs, Unfinished: s.jobs, Sealer: fakeSealer{},
		Recordings: fakeRecordings{segments: []meetings.RecordedSegment{
			{Number: 1, Place: meetings.Span{End: 30 * time.Second}, Audio: meetings.SegmentAudio{MediaType: "audio/webm"}},
			{Number: 2, Place: meetings.Span{Start: time.Minute, End: 90 * time.Second}, Audio: meetings.SegmentAudio{MediaType: "audio/mp4"}},
		}},
	})
	return s
}

func (s runSetting) run(ctx context.Context, t *testing.T) []transcripts.Failure {
	t.Helper()
	failures, err := s.service.TranscribeWaiting(ctx)
	if err != nil {
		t.Fatalf("transcribe waiting: %v", err)
	}
	return failures
}

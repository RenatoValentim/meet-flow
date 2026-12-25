package transcripts

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	// JobLimit is how long the speech service may take for one recording.
	JobLimit = time.Hour

	claimMargin  = 5 * time.Minute
	settleWithin = 10 * time.Second
)

// Failure is an attempt that made no Transcript. Final tells that the platform will not try again by itself.
// Err never holds what was said in the meeting.
type Failure struct {
	Waiting
	Final bool
	Err   error
}

// TranscribeWaiting makes every Transcript that waits for one, in any Organization, one after the other,
// and returns those that failed. Each is claimed first, so two runs never send the same recording. A
// temporary failure is put off for a time that grows with each attempt, up to MaxAttempts. When
// ctx ends, the job running is given back and the rest are left waiting. It returns an error only when
// the waiting Transcripts cannot be listed.
func (s *Service) TranscribeWaiting(ctx context.Context) ([]Failure, error) {
	waiting, err := s.Jobs.WaitingTranscripts(ctx, s.Clock.Now())
	if err != nil {
		return nil, fmt.Errorf("list waiting transcripts: %w", err)
	}
	var failures []Failure
	for _, next := range waiting {
		if ctx.Err() != nil {
			return failures, nil
		}
		if final, err := s.transcribe(ctx, next); err != nil {
			failures = append(failures, Failure{Waiting: next, Final: final, Err: err})
		}
	}
	return failures, nil
}

func (s *Service) transcribe(ctx context.Context, waiting Waiting) (final bool, err error) {
	job, err := s.newID()
	if err != nil {
		return false, err
	}
	now := s.Clock.Now()
	claim := Claim{Waiting: waiting, Job: job, At: now, Until: now.Add(JobLimit + claimMargin)}
	attempt, err := s.Jobs.ClaimTranscript(ctx, claim)
	if err != nil {
		return false, fmt.Errorf("claim transcript: %w", err)
	}
	if attempt == 0 {
		return false, nil
	}
	if cause := s.attempt(ctx, claim, attempt); cause != nil {
		return s.setAside(ctx, claim, attempt, cause)
	}
	return false, nil
}

func (s *Service) attempt(ctx context.Context, claim Claim, attempt int) error {
	if attempt > MaxAttempts {
		return ErrAttemptsUsedUp
	}
	completion, err := s.complete(ctx, claim)
	if err != nil {
		return err
	}
	settling, cancel := settlingContext(ctx)
	defer cancel()
	if _, err := s.Jobs.CompleteTranscript(settling, completion); err != nil {
		return fmt.Errorf("store transcript: %w", err)
	}
	return nil
}

func (s *Service) setAside(ctx context.Context, claim Claim, attempt int, cause error) (final bool, err error) {
	settling, cancel := settlingContext(ctx)
	defer cancel()
	switch {
	case ctx.Err() != nil:
		return false, s.Unfinished.ReleaseTranscript(settling, claim)
	case isPermanent(cause) || attempt >= MaxAttempts:
		return true, errors.Join(cause, s.Unfinished.FailTranscript(settling, claim))
	default:
		return false, errors.Join(cause, s.Unfinished.PostponeTranscript(settling, claim, s.Clock.Now().Add(waitAfter(attempt))))
	}
}

func settlingContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), settleWithin)
}

func (s *Service) complete(ctx context.Context, claim Claim) (Completion, error) {
	segments, err := s.Recordings.RecordedSegments(ctx, claim.Organization, claim.Meeting)
	if err != nil {
		return Completion{}, fmt.Errorf("read recording: %w", err)
	}
	limited, cancel := context.WithTimeout(ctx, JobLimit)
	defer cancel()
	speech, err := s.Speech.Transcribe(limited, jobFor(claim, segments))
	if err != nil {
		return Completion{}, withoutContent(err)
	}
	turns, err := arrange(speech, segments)
	if err != nil {
		return Completion{}, err
	}
	sealed, err := s.sealTurns(claim.Waiting, turns)
	if err != nil {
		return Completion{}, err
	}
	record, err := s.newID()
	if err != nil {
		return Completion{}, err
	}
	at := s.Clock.Now()
	return Completion{
		Claim: claim, At: at, Turns: sealed, VoicesNeedChecking: voicesNeedChecking(speech),
		Record: audit.Record{
			ID: record, Action: audit.ActionTranscriptReady, OrganizationID: string(claim.Organization),
			OccurredAt: at, MeetingID: string(claim.Meeting),
		},
	}, nil
}

func jobFor(claim Claim, segments []meetings.RecordedSegment) Job {
	job := Job{ID: claim.Job, Language: LanguageBrazilianPortuguese}
	for _, segment := range segments {
		job.Segments = append(job.Segments, JobAudio{
			Number: segment.Number, MediaType: segment.Audio.MediaType, Length: segment.Place.End - segment.Place.Start,
			Audio: segment.Audio,
		})
	}
	return job
}

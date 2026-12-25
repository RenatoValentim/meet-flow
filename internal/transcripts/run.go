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

// Failure is a Transcript that could not be made. Err never holds what was said in the meeting.
type Failure struct {
	Waiting
	Err error
}

// TranscribeWaiting makes every Transcript that waits for one, in any Organization, one after the other,
// and returns those that failed. Each is claimed first, so two runs never send the same recording. When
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
			break
		}
		if err := s.transcribe(ctx, next); err != nil {
			failures = append(failures, Failure{Waiting: next, Err: err})
		}
	}
	return failures, nil
}

func (s *Service) transcribe(ctx context.Context, waiting Waiting) error {
	job, err := s.newID()
	if err != nil {
		return err
	}
	now := s.Clock.Now()
	claim := Claim{Waiting: waiting, Job: job, At: now, Until: now.Add(JobLimit + claimMargin)}
	claimed, err := s.Jobs.ClaimTranscript(ctx, claim)
	if err != nil {
		return fmt.Errorf("claim transcript: %w", err)
	}
	if !claimed {
		return nil
	}
	completion, err := s.complete(ctx, claim)
	settling, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleWithin)
	defer cancel()
	if err != nil {
		return s.giveUp(ctx, settling, claim, err)
	}
	if _, err := s.Jobs.CompleteTranscript(settling, completion); err != nil {
		return errors.Join(fmt.Errorf("store transcript: %w", err), s.Jobs.ReleaseTranscript(settling, claim))
	}
	return nil
}

func (s *Service) giveUp(ctx, settling context.Context, claim Claim, cause error) error {
	if ctx.Err() != nil {
		return s.Jobs.ReleaseTranscript(settling, claim)
	}
	return errors.Join(cause, s.Jobs.FailTranscript(settling, claim))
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

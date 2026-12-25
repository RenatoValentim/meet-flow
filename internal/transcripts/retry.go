package transcripts

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	// MaxRetriesADay is how many times people may retry the Transcript of one meeting in any 24 hours
	// (decision D19).
	MaxRetriesADay = 3

	retryWindow = 24 * time.Hour
)

// ErrTranscriptionOff means the platform has no speech service to send a recording to.
var ErrTranscriptionOff = errors.New("transcription is off")

// RetryLimitError means the Transcript was retried MaxRetriesADay times. Wait is how long until the next
// retry is accepted.
type RetryLimitError struct {
	Wait time.Duration
}

// Error says how long to wait.
func (e RetryLimitError) Error() string {
	return "transcript retried too often, wait " + e.Wait.String()
}

// NewRetry is a retry ready to be stored. It is refused when Limit retries or more happened after Since.
type NewRetry struct {
	Waiting
	At     time.Time
	Since  time.Time
	Limit  int
	Record audit.Record
}

// RetryOffer tells what a person may do about a failed Transcript: retry it now when Allowed, or from From on,
// which is zero when no later moment helps.
type RetryOffer struct {
	Allowed bool
	From    time.Time
}

// RetryStore keeps the retries people ask for.
type RetryStore interface {
	// RetryTranscript puts the failed Transcript of the meeting back in progress with no attempt counted,
	// remembers when, and stores retry.Record, in one transaction. It reports false and changes nothing when
	// the Transcript is not failed, the audio is not Available, or the limit of retry is reached.
	RetryTranscript(ctx context.Context, retry NewRetry) (retried bool, err error)
}

// Retry makes the platform try again to transcribe the recording of a meeting whose Transcript failed, and
// returns the Transcript as it is then. A Transcript that is not failed is returned unchanged, so asking
// twice sends the recording once. It returns meetings.ErrMeetingNotFound for a meeting member may not read,
// meetings.ErrEditDenied for one member may read but not edit, meetings.ErrAudioExpired or
// meetings.ErrAudioDiscarded once there is no audio to transcribe, ErrTranscriptionOff, or a RetryLimitError.
func (s *Service) Retry(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string,
) (Transcript, error) {
	meeting, mayEdit, err := s.Meetings.ReadWithEditRight(ctx, member, id, rawMeeting)
	if err != nil {
		return Transcript{}, err
	}
	if !mayEdit {
		return Transcript{}, meetings.ErrEditDenied
	}
	stored, err := s.Store.FindTranscript(ctx, id, meeting.ID)
	if err != nil {
		return Transcript{}, fmt.Errorf("find transcript: %w", err)
	}
	if stored.Status == StatusFailed {
		if err := s.retry(ctx, member, meeting, stored); err != nil {
			return Transcript{}, err
		}
	}
	return s.Read(ctx, member, id, rawMeeting)
}

func (s *Service) retry(ctx context.Context, member organizations.Member, meeting meetings.Meeting, stored StoredTranscript) error {
	now := s.Clock.Now()
	if err := s.checkRetry(meeting, stored, now); err != nil {
		return err
	}
	record, err := s.newID()
	if err != nil {
		return err
	}
	_, err = s.Retries.RetryTranscript(ctx, NewRetry{
		Waiting: Waiting{Organization: meeting.Organization, Meeting: meeting.ID}, At: now, Since: now.Add(-retryWindow), Limit: MaxRetriesADay,
		Record: audit.Record{
			ID: record, Actor: member.User, Action: audit.ActionTranscriptRetried, OrganizationID: string(meeting.Organization),
			OccurredAt: now, MeetingID: string(meeting.ID),
		},
	})
	if err != nil {
		return fmt.Errorf("retry transcript: %w", err)
	}
	return nil
}

func (s *Service) checkRetry(meeting meetings.Meeting, stored StoredTranscript, now time.Time) error {
	switch {
	case meeting.AudioState == meetings.AudioExpired:
		return meetings.ErrAudioExpired
	case meeting.AudioState == meetings.AudioDiscarded:
		return meetings.ErrAudioDiscarded
	case s.Speech == nil:
		return ErrTranscriptionOff
	}
	if from := nextRetry(stored.RetriedAt); from.After(now) {
		return RetryLimitError{Wait: from.Sub(now)}
	}
	return nil
}

func nextRetry(retried []time.Time) time.Time {
	if len(retried) < MaxRetriesADay {
		return time.Time{}
	}
	ordered := slices.SortedFunc(slices.Values(retried), time.Time.Compare)
	return ordered[len(ordered)-MaxRetriesADay].Add(retryWindow)
}

func (s *Service) offerRetry(meeting meetings.Meeting, stored StoredTranscript) RetryOffer {
	now := s.Clock.Now()
	err := s.checkRetry(meeting, stored, now)
	var limit RetryLimitError
	if errors.As(err, &limit) {
		return RetryOffer{From: now.Add(limit.Wait)}
	}
	return RetryOffer{Allowed: err == nil}
}

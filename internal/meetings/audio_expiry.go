package meetings

import (
	"context"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// ExpiringAudio names the audio of a Recorded meeting whose retention ended.
type ExpiringAudio struct {
	Organization organizations.ID
	Meeting      MeetingID
}

// NewExpiry is the expiry of the audio of one meeting ready to be stored. At is when the audio expired and
// Record is the Audit Record of the expiry, which has no actor and holds identifiers only.
type NewExpiry struct {
	Organization organizations.ID
	Meeting      MeetingID
	At           time.Time
	Record       audit.Record
}

// ExpiryStore finds and marks audio whose retention ended, across every Organization.
type ExpiryStore interface {
	// AudioDueForExpiry returns the audio of every meeting, in any Organization, that became Recorded at or
	// before recordedUntil and whose audio is still Available. It sees nothing else.
	AudioDueForExpiry(ctx context.Context, recordedUntil time.Time) ([]ExpiringAudio, error)
	// ExpireAudio marks the Available audio of the meeting as Expired and stores expiry.Record in the same
	// transaction, within the scope of the meeting's Organization. It reports false and stores nothing when
	// the audio is not Available, so a repeated or concurrent expiry changes nothing.
	ExpireAudio(ctx context.Context, expiry NewExpiry) (expired bool, err error)
}

// ExpireAudio deletes the audio of every meeting that became Recorded AudioRetention ago or earlier, in
// every Organization, and marks it Expired with an Audit Record that has no actor. For each meeting it
// removes the stored files first and marks the audio expired only after they are gone, so a failure
// midway leaves the audio Available and the next run finishes it. A failure on one meeting never stops the
// others; it is returned in the result. It returns an error only when the due audio cannot be listed.
func (s *Service) ExpireAudio(ctx context.Context) (ExpiryResult, error) {
	at := s.Clock.Now()
	due, err := s.Expiry.AudioDueForExpiry(ctx, at.Add(-AudioRetention))
	if err != nil {
		return ExpiryResult{}, fmt.Errorf("list audio due for expiry: %w", err)
	}
	var result ExpiryResult
	for _, audio := range due {
		expired, err := s.expire(ctx, audio, at)
		switch {
		case err != nil:
			result.Failures = append(result.Failures, ExpiryFailure{Organization: audio.Organization, Meeting: audio.Meeting, Err: err})
		case expired:
			result.Expired++
		}
	}
	return result, nil
}

func (s *Service) expire(ctx context.Context, audio ExpiringAudio, at time.Time) (bool, error) {
	recordID, err := s.newID()
	if err != nil {
		return false, err
	}
	if err := s.Audio.DeleteMeetingAudio(ctx, audio.Organization, audio.Meeting); err != nil {
		return false, fmt.Errorf("delete audio: %w", err)
	}
	expired, err := s.Expiry.ExpireAudio(ctx, NewExpiry{
		Organization: audio.Organization, Meeting: audio.Meeting, At: at,
		Record: audit.Record{
			ID: string(recordID), Action: audit.ActionAudioExpired, OrganizationID: string(audio.Organization),
			OccurredAt: at, MeetingID: string(audio.Meeting),
		},
	})
	if err != nil {
		return false, fmt.Errorf("mark audio expired: %w", err)
	}
	return expired, nil
}

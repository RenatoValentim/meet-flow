package transcripts

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Clock tells the current time.
type Clock interface {
	Now() time.Time
}

// MeetingReader reads a meeting under the one rule for who reads it.
type MeetingReader interface {
	// ReadWithEditRight returns the meeting with its RecordingSummary and whether member may edit it, or
	// meetings.ErrMeetingNotFound for a meeting that does not exist and for one member may not read, with
	// the same answer for both.
	ReadWithEditRight(ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string) (found meetings.Meeting, mayEdit bool, err error)
}

// RecordingSource gives the platform's own work the audio of a recording.
type RecordingSource interface {
	// RecordedSegments returns every segment of the recording of meeting in order. It fails when its audio
	// is not available.
	RecordedSegments(ctx context.Context, organization organizations.ID, meeting meetings.MeetingID) ([]meetings.RecordedSegment, error)
}

// Dependencies are the collaborators of a Service. Speech is nil when no speech service is configured: then
// no Transcript is made and no retry is offered.
type Dependencies struct {
	Clock       Clock
	Randomness  io.Reader
	Meetings    MeetingReader
	Recordings  RecordingSource
	Speech      SpeechService
	Jobs        JobStore
	Unfinished  UnfinishedStore
	Store       Store
	Retries     RetryStore
	VoiceNames  VoiceNameStore
	Corrections CorrectionStore
	Reviews     ReviewStore
	Sealer      Sealer
}

// Service makes and reads Transcripts.
type Service struct {
	Dependencies
}

// NewService returns a Service that uses dependencies.
func NewService(dependencies Dependencies) *Service {
	return &Service{Dependencies: dependencies}
}

func (s *Service) newID() (string, error) {
	id, err := uuid.NewRandomFromReader(s.Randomness)
	if err != nil {
		return "", fmt.Errorf("generate identifier: %w", err)
	}
	return id.String(), nil
}

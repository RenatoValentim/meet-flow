package meetings

import (
	"context"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// NewDiscard is a discard of audio ready to be stored. Transcript is what happens to a ready Transcript, At is
// when the audio was discarded, and Record is the Audit Record of the discard, which holds identifiers only and
// whose Action names the choice.
type NewDiscard struct {
	Organization organizations.ID
	Meeting      MeetingID
	Transcript   TranscriptChoice
	At           time.Time
	Record       audit.Record
}

// DiscardStore marks the audio of finished recordings as discarded within the active Organization.
type DiscardStore interface {
	// DiscardAudio calls deleteFiles and then marks the audio of the Uploading meeting, or of the Recorded
	// meeting whose audio is Available, as Discarded, in one transaction that also stores discard.Record. An
	// Uploading meeting becomes Recorded. The meeting stays locked meanwhile, so no chunk is accepted
	// in between, and nothing is marked unless deleteFiles succeeds. A Transcript that is not ready is
	// deleted with the audio. A ready one is deleted with everything that depends on it, or kept, as
	// discard.Transcript says, and while that is TranscriptUndecided nothing is discarded and
	// ErrTranscriptUndecided is returned. A Recorded meeting whose audio is already Discarded or Expired is
	// returned unchanged, with nothing called and nothing stored. It returns ErrMeetingNotFound, or a
	// StateRefusal of ErrAudioNotDiscardable naming the current state.
	DiscardAudio(ctx context.Context, discard NewDiscard, deleteFiles func(ctx context.Context) error) (Meeting, error)
}

// DiscardAudio discards the audio of the Uploading or Recorded meeting of Organization id: it deletes every
// stored chunk, then marks the audio Discarded, keeping the meeting readable, and stores an Audit Record
// with identifiers only. A meeting still Uploading becomes Recorded, because no chunk is awaited any more.
// A Transcript that is not ready stops being made. A ready one is kept or erased as choice says, and without a
// choice nothing is discarded and ErrTranscriptUndecided is returned. Discarding again changes nothing and creates nothing, and a failure midway is safe to repeat. After a
// discard no chunk is accepted. It returns ErrMeetingNotFound for a meeting member may not read,
// ErrDiscardAudioDenied unless member is the Meeting Organizer and still a Department Manager or
// Collaborator of its Department, or a StateRefusal of ErrAudioNotDiscardable naming the current state.
// The returned meeting carries its RecordingSummary.
func (s *Service) DiscardAudio(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, choice TranscriptChoice,
) (Meeting, error) {
	actor, found, err := s.readableMeeting(ctx, member, id, rawMeeting)
	if err != nil {
		return Meeting{}, err
	}
	if err := authorize(actor, found, ActionDiscardAudio); err != nil {
		return Meeting{}, err
	}
	if found.Status != StatusUploading && found.Status != StatusRecorded {
		return Meeting{}, StateRefusal{Refusal: ErrAudioNotDiscardable, Current: found.Status}
	}
	record, err := s.meetingRecord(member, found, choice.discardAction())
	if err != nil {
		return Meeting{}, err
	}
	discarded, err := s.Discarding.DiscardAudio(ctx, NewDiscard{
		Organization: id, Meeting: found.ID, Transcript: choice, At: s.Clock.Now(), Record: record,
	}, func(ctx context.Context) error { return s.Audio.DeleteMeeting(ctx, id, found.ID) })
	if err != nil {
		return Meeting{}, fmt.Errorf("discard audio: %w", err)
	}
	return s.withRecording(ctx, discarded)
}

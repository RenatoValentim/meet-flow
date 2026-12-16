package meetings

import (
	"context"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// RecordingTransition is a pause or a resume of a recording, ready to be stored. ID identifies the
// pause it opens or closes in the store, and At is when it happened. Pause and resume create no Audit
// Record.
type RecordingTransition struct {
	ID           string
	Organization organizations.ID
	Meeting      MeetingID
	At           time.Time
}

// Pause pauses the recording of the Recording meeting of Organization id and keeps when. It returns
// ErrMeetingNotFound for a meeting member may not read, ErrPauseDenied unless member is the Meeting
// Organizer and still a Department Manager or Collaborator of its Department, or a StateRefusal of
// ErrMeetingNotRecording naming the current state.
func (s *Service) Pause(ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string) (Meeting, error) {
	return s.transition(ctx, member, id, rawMeeting, ActionPause, StatusRecording, ErrMeetingNotRecording, s.Recording.PauseRecording)
}

// Resume resumes the recording of the Paused meeting of Organization id and keeps when. It returns
// ErrMeetingNotFound for a meeting member may not read, ErrResumeDenied for the reasons of
// ErrPauseDenied, or a StateRefusal of ErrMeetingNotPaused naming the current state.
func (s *Service) Resume(ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string) (Meeting, error) {
	return s.transition(ctx, member, id, rawMeeting, ActionResume, StatusPaused, ErrMeetingNotPaused, s.Recording.ResumeRecording)
}

func (s *Service) transition(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, action Action,
	required Status, refusal error, store func(context.Context, RecordingTransition) (Meeting, error),
) (Meeting, error) {
	actor, found, err := s.readableMeeting(ctx, member, id, rawMeeting)
	if err != nil {
		return Meeting{}, err
	}
	if err := authorize(actor, found, action); err != nil {
		return Meeting{}, err
	}
	if found.Status != required {
		return Meeting{}, StateRefusal{Refusal: refusal, Current: found.Status}
	}
	transitionID, err := s.newID()
	if err != nil {
		return Meeting{}, err
	}
	changed, err := store(ctx, RecordingTransition{ID: string(transitionID), Organization: id, Meeting: found.ID, At: s.Clock.Now()})
	if err != nil {
		return Meeting{}, fmt.Errorf("%s recording: %w", action, err)
	}
	return presented(changed)
}

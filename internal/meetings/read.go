package meetings

import (
	"context"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Read returns a meeting of Organization id, with its scheduled time in the Organization time zone and, once its recording was finished, its
// RecordingSummary.
// It returns ErrMeetingNotFound for a meeting that does not exist and for one member may not read,
// with the same answer for both.
func (s *Service) Read(ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string) (Meeting, error) {
	found, _, err := s.ReadWithEditRight(ctx, member, id, rawMeeting)
	return found, err
}

// ReadWithEditRight returns what Read returns, and whether member may also edit the meeting, by the
// ActionEdit rule of Allows.
func (s *Service) ReadWithEditRight(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string,
) (found Meeting, mayEdit bool, err error) {
	actor, found, err := s.readableMeeting(ctx, member, id, rawMeeting)
	if err != nil {
		return Meeting{}, false, err
	}
	if found, err = s.withRecording(ctx, found); err != nil {
		return Meeting{}, false, err
	}
	found.CanDiscardAudio = found.holdsFinishedAudio() && authorize(actor, found, ActionDiscardAudio) == nil
	return found, authorize(actor, found, ActionEdit) == nil, nil
}

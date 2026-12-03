package meetings

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// RemoveParticipant removes a participant from a meeting of Organization id. Once recording has
// started, the removal leaves an Audit Record naming the field participants. It returns
// ErrMeetingNotFound for a meeting member may not read, ErrParticipantsDenied unless member may change
// the participants, ErrMeetingCancelled once the meeting was cancelled, ErrParticipantNotListed when
// rawParticipant is not a participant of the meeting, or ErrParticipantRecorded when the participant
// was marked present at the start of recording.
func (s *Service) RemoveParticipant(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting, rawParticipant string,
) error {
	found, err := s.changeable(ctx, member, id, rawMeeting, ActionRemoveParticipant)
	if err != nil {
		return err
	}
	if !isCanonicalUUID(rawParticipant) {
		return ErrParticipantNotListed
	}
	change, err := s.meetingRecord(member, found, audit.ActionMeetingChanged)
	if err != nil {
		return err
	}
	change.ChangedFields = []audit.ChangedField{fieldParticipants}
	if err := s.Roster.RemoveParticipant(ctx, id, found.ID, ParticipantID(rawParticipant), change); err != nil {
		return fmt.Errorf("remove participant: %w", err)
	}
	return nil
}

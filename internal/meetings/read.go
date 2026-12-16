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
	_, found, err := s.readableMeeting(ctx, member, id, rawMeeting)
	if err != nil {
		return Meeting{}, err
	}
	return s.withRecording(ctx, found)
}

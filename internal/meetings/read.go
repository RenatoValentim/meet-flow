package meetings

import (
	"context"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Read returns a meeting of Organization id, with its scheduled time in the Organization time zone.
// It returns ErrMeetingNotFound for a meeting that does not exist and for one member may not read,
// with the same answer for both.
func (s *Service) Read(ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string) (Meeting, error) {
	_, found, err := s.readableMeeting(ctx, member, id, rawMeeting)
	if err != nil {
		return Meeting{}, err
	}
	return presented(found)
}

func parseMeetingID(raw string) (MeetingID, error) {
	parsed, err := uuid.Parse(raw)
	if err != nil || parsed.String() != raw {
		return "", ErrMeetingNotFound
	}
	return MeetingID(raw), nil
}

package meetings

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Read returns a meeting of Organization id, with its scheduled time in the Organization time zone.
// It returns ErrMeetingNotFound for a meeting that does not exist and for one member may not read,
// with the same answer for both.
func (s *Service) Read(ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string) (Meeting, error) {
	_, found, err := s.readable(ctx, member, id, rawMeeting)
	if err != nil {
		return Meeting{}, err
	}
	return presented(found)
}

func (s *Service) readable(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string,
) (Actor, Meeting, error) {
	actor, err := s.actorOf(ctx, member, id)
	if err != nil {
		return Actor{}, Meeting{}, err
	}
	meetingID, err := parseMeetingID(rawMeeting)
	if err != nil {
		return Actor{}, Meeting{}, err
	}
	found, err := s.Store.FindMeeting(ctx, id, meetingID)
	if err != nil {
		return Actor{}, Meeting{}, fmt.Errorf("find meeting: %w", err)
	}
	request := AccessRequest{Action: ActionRead, Department: found.Department, Organizer: found.Organizer}
	if !Allows(actor, request) {
		return Actor{}, Meeting{}, ErrMeetingNotFound
	}
	return actor, found, nil
}

func parseMeetingID(raw string) (MeetingID, error) {
	parsed, err := uuid.Parse(raw)
	if err != nil || parsed.String() != raw {
		return "", ErrMeetingNotFound
	}
	return MeetingID(raw), nil
}

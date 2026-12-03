package meetings

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// AddParticipant adds an internal or external participant to a meeting of Organization id and returns
// it. It returns ErrMeetingNotFound for a meeting member may not read, ErrAccessDenied unless member
// is the Meeting Organizer, ErrInvalidParticipant, ErrParticipantNotFound for an internal participant
// that is not an active Membership of the Organization, or ErrTooManyParticipants.
func (s *Service) AddParticipant(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, input ParticipantInput,
) (Participant, error) {
	actor, found, err := s.readableMeeting(ctx, member, id, rawMeeting)
	if err != nil {
		return Participant{}, err
	}
	if !Allows(actor, AccessRequest{Action: ActionAddParticipant, Department: found.Department, Organizer: found.Organizer}) {
		return Participant{}, ErrAccessDenied
	}
	if found.Status == StatusCancelled {
		return Participant{}, ErrMeetingCancelled
	}
	participant, err := parseParticipant(input)
	if err != nil {
		return Participant{}, err
	}
	change, err := s.meetingRecord(member, found, audit.ActionMeetingChanged)
	if err != nil {
		return Participant{}, err
	}
	change.ChangedFields = []audit.ChangedField{fieldParticipants}
	added, err := s.Roster.AddParticipant(ctx, id, found.ID, participant, s.Clock.Now(), change)
	if err != nil {
		return Participant{}, fmt.Errorf("add participant: %w", err)
	}
	return added, nil
}

// Participants lists the participants of a meeting of Organization id that member may read. It
// returns ErrMeetingNotFound for a meeting that does not exist and for one member may not read.
func (s *Service) Participants(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string,
) ([]Participant, error) {
	_, found, err := s.readableMeeting(ctx, member, id, rawMeeting)
	if err != nil {
		return nil, err
	}
	listed, err := s.Roster.ListParticipants(ctx, id, found.ID)
	if err != nil {
		return nil, fmt.Errorf("list participants: %w", err)
	}
	return listed, nil
}

func (s *Service) readableMeeting(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string,
) (Actor, Meeting, error) {
	actor, err := s.actorOf(ctx, member, id)
	if err != nil {
		return Actor{}, Meeting{}, err
	}
	if !isCanonicalUUID(rawMeeting) {
		return Actor{}, Meeting{}, ErrMeetingNotFound
	}
	found, err := s.Store.FindMeeting(ctx, id, MeetingID(rawMeeting))
	if err != nil {
		return Actor{}, Meeting{}, fmt.Errorf("find meeting: %w", err)
	}
	participant, err := s.isParticipant(ctx, id, found.ID, actor)
	if err != nil {
		return Actor{}, Meeting{}, err
	}
	if !CanRead(actor, found, participant) {
		return Actor{}, Meeting{}, ErrMeetingNotFound
	}
	return actor, found, nil
}

func (s *Service) isParticipant(ctx context.Context, id organizations.ID, meeting MeetingID, actor Actor) (bool, error) {
	if actor.Membership == "" {
		return false, nil
	}
	participant, err := s.Roster.IsParticipant(ctx, id, meeting, actor.Membership)
	if err != nil {
		return false, fmt.Errorf("check participant: %w", err)
	}
	return participant, nil
}

package meetings

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Create creates a Scheduled meeting in a Department of Organization id, with member as its Meeting
// Organizer. The scheduled time is stored in UTC and returned in the Organization time zone. It
// returns ErrAccessDenied unless member is a Department Manager or Collaborator of the Department,
// ErrInvalidTitle, ErrInvalidAgenda, organizations.ErrDepartmentNotFound, or ErrDepartmentInactive.
func (s *Service) Create(ctx context.Context, member organizations.Member, id organizations.ID, input Input) (Meeting, error) {
	department, err := organizations.ParseDepartmentID(input.Department)
	if err != nil {
		return Meeting{}, err
	}
	actor, err := s.actorOf(ctx, member, id)
	if err != nil {
		return Meeting{}, err
	}
	if !Allows(actor, AccessRequest{Action: ActionCreate, Department: department}) {
		return Meeting{}, ErrAccessDenied
	}
	meeting, err := s.newMeeting(id, department, actor, input)
	if err != nil {
		return Meeting{}, err
	}
	created, err := s.Store.CreateMeeting(ctx, meeting)
	if err != nil {
		return Meeting{}, fmt.Errorf("create meeting: %w", err)
	}
	return presented(created)
}

func (s *Service) newMeeting(
	id organizations.ID, department organizations.DepartmentID, actor Actor, input Input,
) (NewMeeting, error) {
	title, err := parseTitle(input.Title)
	if err != nil {
		return NewMeeting{}, err
	}
	agenda, err := parseAgenda(input.Agenda)
	if err != nil {
		return NewMeeting{}, err
	}
	meetingID, err := s.newID()
	if err != nil {
		return NewMeeting{}, err
	}
	return NewMeeting{
		ID: meetingID, Organization: id, Department: department, Organizer: actor.Membership, Title: title,
		Agenda: agenda, ScheduledAt: inUTC(input.ScheduledAt), CreatedAt: s.Clock.Now(), Confidential: input.Confidential,
	}, nil
}

func presented(meeting Meeting) (Meeting, error) {
	local, err := inOrganizationZone(meeting)
	if err != nil {
		return Meeting{}, fmt.Errorf("present scheduled time: %w", err)
	}
	return local, nil
}

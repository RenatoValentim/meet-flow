package transcripts

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func (s *Service) editable(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string,
) (meetings.Meeting, StoredTranscript, error) {
	meeting, mayEdit, err := s.Meetings.ReadWithEditRight(ctx, member, id, rawMeeting)
	if err != nil {
		return meetings.Meeting{}, StoredTranscript{}, err
	}
	if !mayEdit {
		return meetings.Meeting{}, StoredTranscript{}, meetings.ErrEditDenied
	}
	stored, err := s.Store.FindTranscript(ctx, id, meeting.ID)
	if err != nil {
		return meetings.Meeting{}, StoredTranscript{}, fmt.Errorf("find transcript: %w", err)
	}
	return meeting, stored, nil
}

func (s *Service) recordOf(member organizations.Member, of Waiting, action audit.Action) (audit.Record, error) {
	id, err := s.newID()
	if err != nil {
		return audit.Record{}, err
	}
	return audit.Record{
		ID: id, Actor: member.User, Action: action, OrganizationID: string(of.Organization), OccurredAt: s.Clock.Now(), MeetingID: string(of.Meeting),
	}, nil
}

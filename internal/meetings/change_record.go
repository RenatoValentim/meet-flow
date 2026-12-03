package meetings

import (
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Field names a part of a meeting that an Audit Record names when it changes.
type Field string

// FieldParticipants is the list of participants of a meeting.
const FieldParticipants Field = "participants"

// ChangeRecord builds the Audit Record of a change to the fields of a meeting by member. It names the
// meeting and the fields and never their content. A store keeps it only when the meeting is no longer
// Scheduled, so every change after recording starts is traced.
func (s *Service) ChangeRecord(
	member organizations.Member, id organizations.ID, meeting MeetingID, action audit.Action, fields ...Field,
) (audit.MeetingRecord, error) {
	recordID, err := s.newID()
	if err != nil {
		return audit.MeetingRecord{}, fmt.Errorf("identify audit record: %w", err)
	}
	names := make([]string, len(fields))
	for i, field := range fields {
		names[i] = string(field)
	}
	return audit.MeetingRecord{
		Record: audit.Record{
			ID: string(recordID), Actor: member.User, Action: action, OrganizationID: string(id), OccurredAt: s.Clock.Now(),
		},
		MeetingID: string(meeting), Fields: names,
	}, nil
}

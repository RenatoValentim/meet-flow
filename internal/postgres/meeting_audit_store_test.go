package postgres_test

import (
	"context"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func TestIntegrationAParticipantAddedAfterRecordingStartsLeavesAnAuditRecordWithoutContent(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	notice := publishOrganization(ctx, t, s.store, s.first, "Own")
	before := s.addExternal(ctx, t, "Antes")
	if got := s.meetingRecords(ctx, t); got != 0 {
		t.Fatalf("%d Audit Records for a participant added before the start", got)
	}
	if _, err := s.store.StartRecording(ctx, s.recording(notice.ID, before)); err != nil {
		t.Fatalf("start: %v", err)
	}

	s.addExternal(ctx, t, "Depois Segredo")

	var meeting, fields, action string
	err := s.database.owner.QueryRow(ctx, `SELECT meeting_id::text, array_to_string(changed_fields, ','), action FROM audit_records WHERE meeting_id IS NOT NULL AND action <> 'recording_started'`).
		Scan(&meeting, &fields, &action)
	if err != nil || meeting != string(s.meeting.ID) || fields != "participants" || action != "meeting_changed" {
		t.Fatalf("record %s %s %s, error %v", meeting, fields, action, err)
	}
	var leaked bool
	err = s.database.owner.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM audit_records a WHERE a::text ILIKE '%Segredo%')`).Scan(&leaked)
	if err != nil || leaked {
		t.Fatalf("content leaked into an Audit Record: %v, error %v", leaked, err)
	}
}

func (s participantSetting) meetingRecords(ctx context.Context, t *testing.T) int {
	t.Helper()
	var count int
	if err := s.database.owner.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE meeting_id IS NOT NULL AND action <> 'recording_started'`).Scan(&count); err != nil {
		t.Fatalf("count records: %v", err)
	}
	return count
}

func TestIntegrationAnInternalParticipantAddedTwiceAfterTheStartIsReturnedAgainWithItsIdentifier(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	colleague := s.colleague(ctx, t, "active")
	participant := meetings.Participant{Membership: colleague}

	first, err := s.store.AddParticipant(ctx, s.meeting.Organization, s.meeting.ID, participant, storeNow(), auditChange(s))
	second, secondErr := s.store.AddParticipant(ctx, s.meeting.Organization, s.meeting.ID, participant, storeNow(), auditChange(s))

	if err != nil || secondErr != nil || first.ID == "" || first.ID != second.ID || first.Membership != directory.MembershipID(colleague) {
		t.Fatalf("first %+v (%v), second %+v (%v)", first, err, second, secondErr)
	}
}

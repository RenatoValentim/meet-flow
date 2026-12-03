package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func (s participantSetting) startRecording(ctx context.Context, t *testing.T) {
	t.Helper()
	notice := publishOrganization(ctx, t, s.store, s.first, "Own")
	if _, err := s.store.StartRecording(ctx, s.recording(notice.ID)); err != nil {
		t.Fatalf("start: %v", err)
	}
}

func (s participantSetting) recordsOf(ctx context.Context, t *testing.T, action audit.Action) int {
	t.Helper()
	var count int
	err := s.database.owner.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE meeting_id = $1 AND action = $2`,
		string(s.meeting.ID), string(action)).Scan(&count)
	if err != nil {
		t.Fatalf("count records: %v", err)
	}
	return count
}

func TestIntegrationStartingStoresItsAuditRecordWithoutFieldsAndARefusedStartStoresNone(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	stale := publishOrganization(ctx, t, s.store, s.first, "Own 1")
	current := publishOrganization(ctx, t, s.store, s.first, "Own 2")

	_, refused := s.store.StartRecording(ctx, s.recording(stale.ID))
	if !errors.Is(refused, meetings.ErrNoticeSuperseded) || s.recordsOf(ctx, t, audit.ActionRecordingStarted) != 0 {
		t.Fatalf("refused start: error %v, records %d", refused, s.recordsOf(ctx, t, audit.ActionRecordingStarted))
	}
	start := s.recording(current.ID)
	_, err := s.store.StartRecording(ctx, start)

	var fields string
	scanErr := s.database.owner.QueryRow(ctx, `SELECT COALESCE(array_to_string(changed_fields, ','), '') FROM audit_records WHERE id = $1`,
		start.Record.ID).Scan(&fields)
	if err != nil || s.recordsOf(ctx, t, audit.ActionRecordingStarted) != 1 || scanErr != nil || fields != "" {
		t.Fatalf("start: error %v, records %d, fields %q, %v", err, s.recordsOf(ctx, t, audit.ActionRecordingStarted), fields, scanErr)
	}
}

func TestIntegrationAMeetingInRecordingStillAcceptsEditsAndEachLeavesItsAuditRecord(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecording(ctx, t)
	update := updateOfMeeting(s.first, s.meeting)

	changed, err := s.store.UpdateMeeting(ctx, update)

	if err != nil || changed.Title != "Retro" || changed.Status != meetings.StatusRecording {
		t.Fatalf("changed %+v, error %v", changed, err)
	}
	var action, fields string
	err = s.database.owner.QueryRow(ctx,
		`SELECT action, array_to_string(changed_fields, ',') FROM audit_records WHERE meeting_id = $1 AND action = 'meeting_changed'`, string(s.meeting.ID)).Scan(&action, &fields)
	if err != nil || action != "meeting_changed" || fields != "title,agenda,scheduled_at,confidential" {
		t.Fatalf("record %s %s, error %v", action, fields, err)
	}
}

func TestIntegrationAMeetingInRecordingCannotBeCancelled(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecording(ctx, t)
	record := meetingRecordFor(s.first, s.meeting, audit.ActionMeetingCancelled)

	_, err := s.store.CancelMeeting(ctx, meetings.MeetingCancellation{Organization: s.meeting.Organization, ID: s.meeting.ID, Record: record})

	if !errors.Is(err, meetings.ErrMeetingNotScheduled) || s.status(ctx, t) != meetings.StatusRecording || s.meetingRecords(ctx, t) != 0 {
		t.Fatalf("error %v, status %s, records %d", err, s.status(ctx, t), s.meetingRecords(ctx, t))
	}
}

func TestIntegrationACancelledMeetingNeverStartsRecording(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	notice := publishOrganization(ctx, t, s.store, s.first, "Own")
	record := meetingRecordFor(s.first, s.meeting, audit.ActionMeetingCancelled)
	if _, err := s.store.CancelMeeting(ctx, meetings.MeetingCancellation{Organization: s.meeting.Organization, ID: s.meeting.ID, Record: record}); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	_, err := s.store.StartRecording(ctx, s.recording(notice.ID))

	if !errors.Is(err, meetings.ErrMeetingNotScheduled) || s.status(ctx, t) != meetings.StatusCancelled || s.confirmations(ctx, t) != 0 {
		t.Fatalf("error %v, status %s", err, s.status(ctx, t))
	}
}

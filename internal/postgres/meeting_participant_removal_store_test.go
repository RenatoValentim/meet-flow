package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func (s participantSetting) remove(ctx context.Context, participant meetings.ParticipantID) error {
	return s.store.RemoveParticipant(ctx, s.meeting.Organization, s.meeting.ID, participant, auditChange(s))
}

func (s participantSetting) participantCount(ctx context.Context, t *testing.T) int {
	t.Helper()
	listed, err := s.store.ListParticipants(ctx, s.meeting.Organization, s.meeting.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	return len(listed)
}

func TestIntegrationRemovingAParticipantOfAScheduledMeetingStoresNoAuditRecord(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	ana, bruno := s.addExternal(ctx, t, "Ana"), s.addExternal(ctx, t, "Bruno")

	err := s.remove(ctx, ana)

	listed, _ := s.store.ListParticipants(ctx, s.meeting.Organization, s.meeting.ID)
	if err != nil || len(listed) != 1 || listed[0].ID != bruno || s.meetingRecords(ctx, t) != 0 {
		t.Fatalf("error %v, listed %+v, records %d", err, listed, s.meetingRecords(ctx, t))
	}
}

func TestIntegrationRemovingAParticipantAfterRecordingStartsStoresAnAuditRecordNamingTheField(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	ana := s.addExternal(ctx, t, "Ana")
	s.startRecording(ctx, t)

	err := s.remove(ctx, ana)

	var action, fields string
	scanErr := s.database.owner.QueryRow(ctx,
		`SELECT action, array_to_string(changed_fields, ',') FROM audit_records WHERE meeting_id = $1 AND action <> 'recording_started'`,
		string(s.meeting.ID)).Scan(&action, &fields)
	if err != nil || s.participantCount(ctx, t) != 0 || scanErr != nil || action != "meeting_changed" || fields != "participants" {
		t.Fatalf("error %v, record %s %s (%v)", err, action, fields, scanErr)
	}
}

func TestIntegrationAParticipantMarkedPresentCannotBeRemovedAndLeavesNoRecord(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	ana := s.addExternal(ctx, t, "Ana")
	notice := publishOrganization(ctx, t, s.store, s.first, "Own")
	if _, err := s.store.StartRecording(ctx, s.recording(notice.ID, ana)); err != nil {
		t.Fatalf("start: %v", err)
	}

	err := s.remove(ctx, ana)

	if !errors.Is(err, meetings.ErrParticipantRecorded) || s.participantCount(ctx, t) != 1 || s.meetingRecords(ctx, t) != 0 {
		t.Fatalf("error %v, participants %d, records %d", err, s.participantCount(ctx, t), s.meetingRecords(ctx, t))
	}
}

func TestIntegrationOnlyAParticipantOfThatMeetingInThatOrganizationCanBeRemoved(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	ana := s.addExternal(ctx, t, "Ana")
	other := newMeetingFor(s.first)
	if _, err := s.store.CreateMeeting(ctx, other); err != nil {
		t.Fatalf("create: %v", err)
	}

	unknown := s.remove(ctx, meetings.ParticipantID(uuid.NewString()))
	ofAnotherMeeting := s.store.RemoveParticipant(ctx, other.Organization, other.ID, ana, auditChange(s))
	ofAnotherOrganization := s.store.RemoveParticipant(ctx, organizations.ID(s.second.organization), s.meeting.ID, ana, auditChange(s))

	for name, err := range map[string]error{"unknown": unknown, "another meeting": ofAnotherMeeting, "another Organization": ofAnotherOrganization} {
		if !errors.Is(err, meetings.ErrParticipantNotListed) {
			t.Errorf("%s: error %v", name, err)
		}
	}
	if s.participantCount(ctx, t) != 1 {
		t.Fatalf("a refused removal changed the participants")
	}
}

func TestIntegrationRemovingAParticipantReportsAnUnavailableDatabase(t *testing.T) {
	store, _ := newStoreWithAdmin(context.Background(), t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := store.RemoveParticipant(ctx, organizations.ID(uuid.NewString()), meetings.MeetingID(uuid.NewString()),
		meetings.ParticipantID(uuid.NewString()), audit.Record{})

	if err == nil || errors.Is(err, meetings.ErrParticipantNotListed) {
		t.Fatalf("error %v, want a database failure", err)
	}
}

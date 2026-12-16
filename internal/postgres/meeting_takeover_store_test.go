package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const countTakeoverAudit = `SELECT count(*) FROM audit_records WHERE meeting_id = $1 AND action = 'recording_taken_over'`

func (s participantSetting) takeover(secret string) meetings.NewTakeover {
	return meetings.NewTakeover{
		Organization: s.meeting.Organization, Meeting: s.meeting.ID, DeviceSecretHash: meetings.HashDeviceSecret(secret),
		Record: meetingRecordFor(s.first, s.meeting, audit.ActionRecordingTakenOver),
	}
}

func TestIntegrationATakeoverReplacesTheDeviceHashAndStoresItsAuditRecordTogether(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "first")
	err := s.store.TakeOverRecording(ctx, s.takeover("second"))
	if _, pauseErr := s.store.PauseRecording(ctx, s.transition(storeNow())); err != nil || pauseErr != nil {
		t.Fatalf("takeover %v, pause %v", err, pauseErr)
	}
	err = s.store.TakeOverRecording(ctx, s.takeover("third"))

	got, readErr := s.store.DeviceSecretHash(ctx, s.meeting.Organization, s.meeting.ID)
	var audited int
	if countErr := s.database.owner.QueryRow(ctx, countTakeoverAudit, string(s.meeting.ID)).Scan(&audited); countErr != nil {
		t.Fatalf("count: %v", countErr)
	}
	if err != nil || readErr != nil || got != meetings.HashDeviceSecret("third") || audited != 2 {
		t.Fatalf("error %v (%v), hash %x, audit records %d", err, readErr, got, audited)
	}
}

func TestIntegrationATakeoverIsRefusedOutsideRecordingAndPausedAndChangesNothing(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)

	scheduled := s.store.TakeOverRecording(ctx, s.takeover("second"))
	missing := s.takeover("second")
	missing.Meeting = "00000000-0000-4000-8000-000000000000"
	absent := s.store.TakeOverRecording(ctx, missing)
	elsewhere := s.takeover("second")
	elsewhere.Organization = organizations.ID(s.second.organization)
	crossed := s.store.TakeOverRecording(ctx, elsewhere)

	var refusal meetings.StateRefusal
	if !errors.Is(scheduled, meetings.ErrMeetingNotAcceptingAudio) || !errors.As(scheduled, &refusal) || refusal.Current != meetings.StatusScheduled ||
		!errors.Is(absent, meetings.ErrMeetingNotFound) || !errors.Is(crossed, meetings.ErrMeetingNotFound) {
		t.Fatalf("scheduled %v, absent %v, crossed %v", scheduled, absent, crossed)
	}
	var audited int
	if err := s.database.owner.QueryRow(ctx, countTakeoverAudit, string(s.meeting.ID)).Scan(&audited); err != nil || audited != 0 {
		t.Fatalf("audit records %d, error %v", audited, err)
	}
}

func TestIntegrationTheApplicationMayChangeOnlyTheSecretHashOfARecordingDevice(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	for column, want := range map[string]bool{"secret_hash": true, "meeting_id": false, "organization_id": false, "created_at": false} {
		var held bool
		err := f.database.restricted.QueryRow(ctx,
			`SELECT has_column_privilege(current_user, 'recording_devices', $1, 'UPDATE')`, column).Scan(&held)
		if err != nil || held != want {
			t.Errorf("%s: held = %v, want %v, error %v", column, held, want, err)
		}
	}
}

func TestIntegrationAnActiveOrganizationChangesOnlyItsOwnRecordingDevices(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedDevices(ctx, t)

	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		tag, err := tx.Exec(ctx, `UPDATE recording_devices SET secret_hash = decode(repeat('cd', 32), 'hex')`)
		if err != nil || tag.RowsAffected() != 1 {
			t.Errorf("changed %d rows, error %v, want 1", tag.RowsAffected(), err)
		}
	})
}

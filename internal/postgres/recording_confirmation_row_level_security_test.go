package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	seedConfirmation = `INSERT INTO recording_confirmations
		(id, organization_id, meeting_id, membership_id, platform_notice_id, notice_version, confirmed_at)
		SELECT $2, mt.organization_id, mt.id, mt.organizer_membership_id, $3, 1, now() FROM meetings mt WHERE mt.organization_id = $1`
	seedAttendance = `INSERT INTO recording_attendances (confirmation_id, organization_id, participant_id)
		SELECT c.id, c.organization_id, p.id FROM recording_confirmations c
		JOIN meeting_participants p ON p.meeting_id = c.meeting_id WHERE c.organization_id = $1`
	insertScopedConfirmation = `INSERT INTO recording_confirmations
		(id, organization_id, meeting_id, membership_id, platform_notice_id, notice_version, confirmed_at)
		SELECT $3, $2, mt.id, mt.organizer_membership_id, $4, 1, now() FROM meetings mt WHERE mt.organization_id = $1`
	insertPlatformConfirmation = `INSERT INTO recording_confirmations
		(id, organization_id, meeting_id, membership_id, platform_notice_id, notice_version, confirmed_at)
		VALUES ($1, $2, $3, $4, $5, 2, now())`
	insertScopedAttendance = `INSERT INTO recording_attendances (confirmation_id, organization_id, participant_id)
		SELECT c.id, $2, p.id FROM recording_confirmations c
		JOIN meeting_participants p ON p.meeting_id = c.meeting_id WHERE c.organization_id = $1`
)

func (f isolationFixture) seedConfirmations(ctx context.Context, t *testing.T) {
	t.Helper()
	f.seedMeetingsAndParticipants(ctx, t)
	notice := uuid.NewString()
	tag, err := f.database.owner.Exec(ctx, insertPlatformNoticeRow, notice, 1, f.first.user)
	requireExec(t, tag, err)
	for _, owner := range []tenant{f.first, f.second} {
		tag, err := f.database.owner.Exec(ctx, seedConfirmation, owner.organization, uuid.NewString(), notice)
		requireExec(t, tag, err)
		tag, err = f.database.owner.Exec(ctx, seedAttendance, owner.organization)
		requireExec(t, tag, err)
	}
}

func TestIntegrationConfirmationsAndAttendancesAreVisibleOnlyInsideTheirOwnOrganization(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedConfirmations(ctx, t)

	for _, table := range []string{"recording_confirmations", "recording_attendances"} {
		f.inScope(ctx, t, "", "", func(tx pgx.Tx) {
			if got := countIn(ctx, t, tx, table); got != 0 {
				t.Errorf("%s: %d rows visible without a scope", table, got)
			}
		})
		wantPlatform := 0
		if table == "recording_confirmations" {
			wantPlatform = 2
		}
		f.inScope(ctx, t, platformScope, "on", func(tx pgx.Tx) {
			if got := countIn(ctx, t, tx, table); got != wantPlatform {
				t.Errorf("%s: platform scope sees %d rows, want %d", table, got, wantPlatform)
			}
		})
		f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
			if got := countIn(ctx, t, tx, table); got != 1 {
				t.Errorf("%s: %d rows visible, want 1", table, got)
			}
		})
	}
}

func TestIntegrationAnActiveOrganizationCannotWriteConfirmationsOrAttendancesForAnother(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedConfirmations(ctx, t)
	notice := uuid.NewString()
	tag, err := f.database.owner.Exec(ctx, insertPlatformNoticeRow, notice, 2, f.first.user)
	requireExec(t, tag, err)

	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, insertScopedConfirmation, f.first.organization, f.second.organization, uuid.NewString(), notice)
		requireRowSecurityRefusal(t, "recording confirmation", err)
	})
	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, insertScopedAttendance, f.first.organization, f.second.organization)
		requireRowSecurityRefusal(t, "recording attendance", err)
	})
}

func TestIntegrationThePlatformScopeCanReadButNeverWriteConfirmations(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedConfirmations(ctx, t)
	notice := uuid.NewString()
	tag, err := f.database.owner.Exec(ctx, insertPlatformNoticeRow, notice, 2, f.first.user)
	requireExec(t, tag, err)

	var meeting, membership string
	err = f.database.owner.QueryRow(ctx, `SELECT id, organizer_membership_id FROM meetings WHERE organization_id = $1`, f.first.organization).Scan(&meeting, &membership)
	if err != nil {
		t.Fatalf("read meeting: %v", err)
	}

	f.inScope(ctx, t, platformScope, "on", func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, insertPlatformConfirmation, uuid.NewString(), f.first.organization, meeting, membership, notice)
		requireRowSecurityRefusal(t, "recording confirmation", err)
	})
}

func TestIntegrationConfirmationsAreForcedUnderRowLevelSecurityAndNeverChangedOrDeleted(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)

	for _, table := range []string{"recording_confirmations", "recording_attendances"} {
		var enabled, forced bool
		err := f.database.owner.QueryRow(ctx,
			`SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = $1::regclass`, table).Scan(&enabled, &forced)
		if err != nil || !enabled || !forced {
			t.Fatalf("%s: enabled %v, forced %v, error %v", table, enabled, forced, err)
		}
		for _, privilege := range []string{"UPDATE", "DELETE", "TRUNCATE"} {
			var held bool
			err := f.database.restricted.QueryRow(ctx, `SELECT has_table_privilege(current_user, $1, $2)`, table, privilege).Scan(&held)
			if err != nil || held {
				t.Errorf("%s %s: held = %v, error %v", table, privilege, held, err)
			}
		}
	}
}

func TestIntegrationTheApplicationNeverChangesWhoOrganizesOrWhichDepartmentOwnsAMeeting(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)

	for column, want := range map[string]bool{"status": true, "organizer_membership_id": false, "department_id": false, "confidential": true, "audio_state": true, "recorded_at": true} {
		var held bool
		err := f.database.restricted.QueryRow(ctx, `SELECT has_column_privilege(current_user, 'meetings', $1, 'UPDATE')`, column).Scan(&held)
		if err != nil || held != want {
			t.Errorf("update %s: held = %v, error %v, want %v", column, held, err, want)
		}
	}
}

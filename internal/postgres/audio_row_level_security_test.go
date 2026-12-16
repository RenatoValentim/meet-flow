package postgres_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

const (
	seedDevice = `INSERT INTO recording_devices (meeting_id, organization_id, secret_hash, created_at)
		SELECT mt.id, mt.organization_id, decode(repeat('ab', 32), 'hex'), now() FROM meetings mt WHERE mt.organization_id = $1`
	insertScopedDevice = `INSERT INTO recording_devices (meeting_id, organization_id, secret_hash, created_at)
		SELECT mt.id, $2, decode(repeat('ab', 32), 'hex'), now() FROM meetings mt WHERE mt.organization_id = $1`
)

func (f isolationFixture) seedDevices(ctx context.Context, t *testing.T) {
	t.Helper()
	f.seedMeetings(ctx, t)
	for _, owner := range []tenant{f.first, f.second} {
		tag, err := f.database.owner.Exec(ctx, seedDevice, owner.organization)
		requireExec(t, tag, err)
	}
}

func TestIntegrationRecordingDevicesAreVisibleOnlyInsideTheirOwnOrganization(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedDevices(ctx, t)

	f.inScope(ctx, t, "", "", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "recording_devices"); got != 0 {
			t.Errorf("%d rows visible without a scope", got)
		}
	})
	f.inScope(ctx, t, platformScope, "on", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "recording_devices"); got != 0 {
			t.Errorf("platform scope sees %d rows", got)
		}
	})
	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "recording_devices"); got != 1 {
			t.Errorf("%d rows visible, want 1", got)
		}
	})
}

func TestIntegrationAnActiveOrganizationCannotWriteARecordingDeviceForAnother(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedMeetings(ctx, t)

	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, insertScopedDevice, f.first.organization, f.second.organization)
		requireRowSecurityRefusal(t, "recording device", err)
	})
}

func TestIntegrationRecordingDevicesAreForcedUnderRowLevelSecurityAndNeverChangedOrDeleted(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)

	var enabled, forced bool
	err := f.database.owner.QueryRow(ctx,
		`SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = 'recording_devices'::regclass`).Scan(&enabled, &forced)
	if err != nil || !enabled || !forced {
		t.Fatalf("enabled %v, forced %v, error %v", enabled, forced, err)
	}
	for _, privilege := range []string{"UPDATE", "DELETE", "TRUNCATE"} {
		var held bool
		err := f.database.restricted.QueryRow(ctx, `SELECT has_table_privilege(current_user, 'recording_devices', $1)`, privilege).Scan(&held)
		if err != nil || held {
			t.Errorf("%s: held = %v, error %v", privilege, held, err)
		}
	}
}

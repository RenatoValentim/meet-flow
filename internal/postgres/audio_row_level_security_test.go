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

const (
	seedChunk = `INSERT INTO audio_chunks (id, organization_id, meeting_id, segment, number, offset_ms, media_type, size_bytes, checksum, received_at)
		SELECT gen_random_uuid(), mt.organization_id, mt.id, 1, 1, 0, 'audio/webm', 1, decode(repeat('ab', 32), 'hex'), now()
		FROM meetings mt WHERE mt.organization_id = $1`
	insertScopedChunk = `INSERT INTO audio_chunks (id, organization_id, meeting_id, segment, number, offset_ms, media_type, size_bytes, checksum, received_at)
		SELECT gen_random_uuid(), $2, mt.id, 1, 1, 0, 'audio/webm', 1, decode(repeat('ab', 32), 'hex'), now()
		FROM meetings mt WHERE mt.organization_id = $1`
)

func TestIntegrationAudioChunksAreVisibleOnlyInsideTheirOwnOrganization(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedMeetings(ctx, t)
	for _, owner := range []tenant{f.first, f.second} {
		tag, err := f.database.owner.Exec(ctx, seedChunk, owner.organization)
		requireExec(t, tag, err)
	}

	for _, c := range []struct {
		name, setting, value string
		want                 int
	}{
		{"no scope", "", "", 0}, {"platform scope", platformScope, "on", 0}, {"own organization", activeOrganization, f.first.organization, 1},
	} {
		f.inScope(ctx, t, c.setting, c.value, func(tx pgx.Tx) {
			if got := countIn(ctx, t, tx, "audio_chunks"); got != c.want {
				t.Errorf("%s: %d rows visible, want %d", c.name, got, c.want)
			}
		})
	}
}

func TestIntegrationAnActiveOrganizationCannotWriteAnAudioChunkForAnother(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedMeetings(ctx, t)

	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, insertScopedChunk, f.first.organization, f.second.organization)
		requireRowSecurityRefusal(t, "audio chunk", err)
	})
}

func TestIntegrationAudioChunksAreForcedUnderRowLevelSecurityAndNeverChangedOrDeleted(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)

	var enabled, forced bool
	err := f.database.owner.QueryRow(ctx,
		`SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = 'audio_chunks'::regclass`).Scan(&enabled, &forced)
	if err != nil || !enabled || !forced {
		t.Fatalf("enabled %v, forced %v, error %v", enabled, forced, err)
	}
	for _, privilege := range []string{"UPDATE", "DELETE", "TRUNCATE"} {
		var held bool
		err := f.database.restricted.QueryRow(ctx, `SELECT has_table_privilege(current_user, 'audio_chunks', $1)`, privilege).Scan(&held)
		if err != nil || held {
			t.Errorf("%s: held = %v, error %v", privilege, held, err)
		}
	}
}

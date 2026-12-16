package postgres_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

const (
	seedSegment = `INSERT INTO recording_segments (meeting_id, segment, organization_id, chunks, end_offset_ms)
		SELECT mt.id, 1, mt.organization_id, 3, 15000 FROM meetings mt WHERE mt.organization_id = $1`
	insertScopedSegment = `INSERT INTO recording_segments (meeting_id, segment, organization_id, chunks, end_offset_ms)
		SELECT mt.id, 1, $2, 3, 15000 FROM meetings mt WHERE mt.organization_id = $1`
)

func TestIntegrationRecordingSegmentsAreVisibleOnlyInsideTheirOwnOrganization(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedMeetings(ctx, t)
	for _, owner := range []tenant{f.first, f.second} {
		tag, err := f.database.owner.Exec(ctx, seedSegment, owner.organization)
		requireExec(t, tag, err)
	}

	for _, c := range []struct {
		name, setting, value string
		want                 int
	}{
		{"no scope", "", "", 0}, {"platform scope", platformScope, "on", 0}, {"own organization", activeOrganization, f.first.organization, 1},
	} {
		f.inScope(ctx, t, c.setting, c.value, func(tx pgx.Tx) {
			if got := countIn(ctx, t, tx, "recording_segments"); got != c.want {
				t.Errorf("%s: %d rows visible, want %d", c.name, got, c.want)
			}
		})
	}
}

func TestIntegrationAnActiveOrganizationCannotWriteARecordingSegmentForAnother(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedMeetings(ctx, t)

	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, insertScopedSegment, f.first.organization, f.second.organization)
		requireRowSecurityRefusal(t, "recording segment", err)
	})
}

func TestIntegrationRecordingSegmentsAreForcedUnderRowLevelSecurityAndNeverChangedOrDeleted(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)

	var enabled, forced bool
	err := f.database.owner.QueryRow(ctx,
		`SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = 'recording_segments'::regclass`).Scan(&enabled, &forced)
	if err != nil || !enabled || !forced {
		t.Fatalf("enabled %v, forced %v, error %v", enabled, forced, err)
	}
	for _, privilege := range []string{"UPDATE", "DELETE", "TRUNCATE"} {
		var held bool
		err := f.database.restricted.QueryRow(ctx, `SELECT has_table_privilege(current_user, 'recording_segments', $1)`, privilege).Scan(&held)
		if err != nil || held {
			t.Errorf("%s: held = %v, error %v", privilege, held, err)
		}
	}
}

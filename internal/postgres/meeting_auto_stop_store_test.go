package postgres_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

const (
	startRecordingOfMeetings = `UPDATE meetings SET status = 'recording' WHERE organization_id = $1`
	updateInPlatformScope    = `UPDATE meetings SET title = 'changed'`
)

func TestIntegrationThePlatformScopeSeesOnlyRecordingAndPausedMeetingsAndChangesNothing(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedConfirmations(ctx, t)
	tag, err := f.database.owner.Exec(ctx, startRecordingOfMeetings, f.first.organization)
	requireExec(t, tag, err)

	f.inScope(ctx, t, platformScope, "on", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "meetings"); got != 1 {
			t.Errorf("platform scope sees %d meetings, want only the recording one", got)
		}
		tag, err := tx.Exec(ctx, updateInPlatformScope)
		if err != nil || tag.RowsAffected() != 0 {
			t.Errorf("platform scope changed %d meetings, error %v", tag.RowsAffected(), err)
		}
	})
	f.inScope(ctx, t, "", "", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "meetings"); got != 0 {
			t.Errorf("no scope sees %d meetings", got)
		}
	})
}

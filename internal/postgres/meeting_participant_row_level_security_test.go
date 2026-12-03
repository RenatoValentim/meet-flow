package postgres_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

const (
	seedParticipant = `INSERT INTO meeting_participants (meeting_id, organization_id, name, created_at)
		SELECT id, organization_id, 'Ana', now() FROM meetings WHERE organization_id = $1`
	insertScopedParticipant = `INSERT INTO meeting_participants (meeting_id, organization_id, name, created_at)
		SELECT id, $2, 'Ana', now() FROM meetings WHERE organization_id = $1`
)

func (f isolationFixture) seedMeetingsAndParticipants(ctx context.Context, t *testing.T) {
	t.Helper()
	f.seedMeetings(ctx, t)
	for _, owner := range []tenant{f.first, f.second} {
		tag, err := f.database.owner.Exec(ctx, seedParticipant, owner.organization)
		requireExec(t, tag, err)
	}
}

func TestIntegrationWithoutAnActiveOrganizationNoParticipantIsVisible(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedMeetingsAndParticipants(ctx, t)

	f.inScope(ctx, t, "", "", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "meeting_participants"); got != 0 {
			t.Errorf("%d participants visible", got)
		}
	})
	f.inScope(ctx, t, platformScope, "on", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "meeting_participants"); got != 0 {
			t.Errorf("platform scope sees %d participants", got)
		}
	})
	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "meeting_participants"); got != 1 {
			t.Errorf("%d participants visible, want 1", got)
		}
	})
}

func TestIntegrationAnActiveOrganizationCannotWriteParticipantsForAnother(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedMeetings(ctx, t)

	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, insertScopedParticipant, f.first.organization, f.second.organization)
		requireRowSecurityRefusal(t, "meeting participant", err)
	})
}

func TestIntegrationRowLevelSecurityIsEnabledAndForcedOnMeetingParticipantsAndOnlyLosesRowsNeverUpdatesThem(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)

	var enabled, forced bool
	err := f.database.owner.QueryRow(ctx,
		`SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = 'meeting_participants'::regclass`).Scan(&enabled, &forced)
	if err != nil || !enabled || !forced {
		t.Fatalf("enabled %v, forced %v, error %v", enabled, forced, err)
	}
	for privilege, want := range map[string]bool{"UPDATE": false, "DELETE": true, "TRUNCATE": false} {
		var held bool
		err := f.database.restricted.QueryRow(ctx, `SELECT has_table_privilege(current_user, 'meeting_participants', $1)`, privilege).Scan(&held)
		if err != nil || held != want {
			t.Errorf("%s: held = %v, error %v, want %v", privilege, held, err, want)
		}
	}
}

package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	seedMeeting = `INSERT INTO meetings (id, organization_id, department_id, organizer_membership_id, title, agenda, status, created_at)
		VALUES ($1, $2, $3, $4, 'Planning', '', 'scheduled', $5)`
	insertScopedMeeting = `INSERT INTO meetings (id, organization_id, department_id, organizer_membership_id, title, agenda, status, created_at)
		VALUES ($1, $2, $3, $4, 'Planning', '', 'scheduled', now())`
)

func (f isolationFixture) seedMeetings(ctx context.Context, t *testing.T) {
	t.Helper()
	for _, owner := range []tenant{f.first, f.second} {
		tag, err := f.database.owner.Exec(ctx, seedMeeting, uuid.NewString(), owner.organization, owner.department,
			owner.membership, storeNow())
		requireExec(t, tag, err)
	}
}

func TestIntegrationWithoutAScopeNoMeetingIsVisible(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedMeetings(ctx, t)

	f.inScope(ctx, t, "", "", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "meetings"); got != 0 {
			t.Errorf("%d meetings visible", got)
		}
	})
}

func TestIntegrationAnActiveOrganizationSeesOnlyItsOwnMeetings(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedMeetings(ctx, t)

	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "meetings"); got != 1 {
			t.Errorf("%d meetings visible, want 1", got)
		}
	})
}

func TestIntegrationPlatformScopeAndActingUsersSeeNoMeetings(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedMeetings(ctx, t)

	f.inScope(ctx, t, platformScope, "on", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "meetings"); got != 0 {
			t.Errorf("platform scope sees %d meetings, want none", got)
		}
	})
	f.inScope(ctx, t, actingUser, f.first.user, func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "meetings"); got != 0 {
			t.Errorf("an acting user sees %d meetings, want none", got)
		}
	})
}

func TestIntegrationAnActiveOrganizationCannotInsertAMeetingForAnother(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)

	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, insertScopedMeeting, uuid.NewString(), f.second.organization, f.second.department, f.second.membership)
		requireRowSecurityRefusal(t, "meeting", err)
	})
}

func TestIntegrationAnActiveOrganizationCannotMoveItsMeetingToAnother(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedMeetings(ctx, t)

	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, `UPDATE meetings SET organization_id = $1`, f.second.organization)
		requireRowSecurityRefusal(t, "meeting", err)
	})
}

func TestIntegrationApplicationRoleNeverUpdatesOrDeletesMeetingsDirectly(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)

	for _, privilege := range []string{"UPDATE", "DELETE", "TRUNCATE"} {
		var held bool
		err := f.database.restricted.QueryRow(ctx, `SELECT has_table_privilege(current_user, 'meetings', $1)`, privilege).Scan(&held)
		if err != nil || held {
			t.Errorf("%s on meetings: held = %v, error %v", privilege, held, err)
		}
	}
}

func TestIntegrationRowLevelSecurityIsEnabledAndForcedOnMeetings(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)

	var enabled, forced bool
	err := f.database.owner.QueryRow(ctx,
		`SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = 'meetings'::regclass`).Scan(&enabled, &forced)

	if err != nil || !enabled || !forced {
		t.Fatalf("enabled %v, forced %v, error %v", enabled, forced, err)
	}
}

package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	insertOrganizationNoticeRow = `INSERT INTO organization_recording_notices (id, organization_id, version, body, published_by, published_at)
		VALUES ($1, $2, 1, 'Notice', $3, now())`
	insertPlatformNoticeRow = `INSERT INTO platform_recording_notices (id, version, body, published_by, published_at)
		VALUES ($1, $2, 'Notice', $3, now())`
)

func (f isolationFixture) seedNotices(ctx context.Context, t *testing.T) {
	t.Helper()
	for _, owner := range []tenant{f.first, f.second} {
		tag, err := f.database.owner.Exec(ctx, insertOrganizationNoticeRow, uuid.NewString(), owner.organization, owner.user)
		requireExec(t, tag, err)
	}
}

func TestIntegrationWithoutAScopeNoOrganizationNoticeIsVisible(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedNotices(ctx, t)

	f.inScope(ctx, t, "", "", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "organization_recording_notices"); got != 0 {
			t.Errorf("%d notices visible", got)
		}
	})
}

func TestIntegrationAnActiveOrganizationSeesOnlyItsOwnNotices(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedNotices(ctx, t)

	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "organization_recording_notices"); got != 1 {
			t.Errorf("%d notices visible, want 1", got)
		}
	})
}

func TestIntegrationPlatformScopeAndActingUsersSeeNoOrganizationNotices(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedNotices(ctx, t)

	f.inScope(ctx, t, platformScope, "on", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "organization_recording_notices"); got != 0 {
			t.Errorf("platform scope sees %d notices, want none", got)
		}
	})
	f.inScope(ctx, t, actingUser, f.first.user, func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "organization_recording_notices"); got != 0 {
			t.Errorf("an acting user sees %d notices, want none", got)
		}
	})
}

func TestIntegrationAnActiveOrganizationCannotPublishANoticeForAnother(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)

	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, insertOrganizationNoticeRow, uuid.NewString(), f.second.organization, f.first.user)
		requireRowSecurityRefusal(t, "organization notice", err)
	})
}

func TestIntegrationOnlyPlatformScopePublishesTheDefaultNotice(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)

	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, insertPlatformNoticeRow, uuid.NewString(), 1, f.first.user)
		requireRowSecurityRefusal(t, "default notice from an Organization", err)
	})
	f.inScope(ctx, t, "", "", func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, insertPlatformNoticeRow, uuid.NewString(), 1, f.first.user)
		requireRowSecurityRefusal(t, "default notice without a scope", err)
	})
	f.inScope(ctx, t, platformScope, "on", func(tx pgx.Tx) {
		if _, err := tx.Exec(ctx, insertPlatformNoticeRow, uuid.NewString(), 1, f.first.user); err != nil {
			t.Errorf("default notice in platform scope: %v", err)
		}
	})
}

func TestIntegrationRowLevelSecurityIsEnabledAndForcedOnNotices(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)

	for _, table := range []string{"platform_recording_notices", "organization_recording_notices"} {
		var enabled, forced bool
		err := f.database.owner.QueryRow(ctx,
			`SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = $1::regclass`, table).Scan(&enabled, &forced)
		if err != nil || !enabled || !forced {
			t.Errorf("%s: enabled %v, forced %v, error %v", table, enabled, forced, err)
		}
	}
}

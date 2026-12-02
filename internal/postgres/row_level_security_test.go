package postgres_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestIntegrationWithoutAScopeNoOrganizationDataIsVisible(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.inScope(ctx, t, "", "", func(tx pgx.Tx) {
		for _, table := range organizationOwnedTables() {
			if got := countIn(ctx, t, tx, table); got != 0 {
				t.Errorf("%s: %d rows visible", table, got)
			}
		}
	})
}

func TestIntegrationAnActiveOrganizationSeesOnlyItsOwnRows(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		for _, table := range organizationOwnedTables() {
			if got := countIn(ctx, t, tx, table); got != 1 {
				t.Errorf("%s: %d rows visible, want 1", table, got)
			}
		}
		var id string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM organizations`).Scan(&id); err != nil || id != f.first.organization {
			t.Errorf("visible organization %s, error %v", id, err)
		}
	})
}

func TestIntegrationAnActingUserSeesOnlyTheirOwnMembershipsAndOrganizations(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.inScope(ctx, t, actingUser, f.first.user, func(tx pgx.Tx) {
		var organization string
		err := tx.QueryRow(ctx, `SELECT organization_id::text FROM memberships`).Scan(&organization)
		if err != nil || organization != f.first.organization {
			t.Errorf("membership organization %s, error %v", organization, err)
		}
		for table, want := range map[string]int{"memberships": 1, "organizations": 1, "invitations": 0, "audit_records": 0} {
			if got := countIn(ctx, t, tx, table); got != want {
				t.Errorf("%s: %d rows visible, want %d", table, got, want)
			}
		}
	})
}

func TestIntegrationPlatformScopeReachesEveryOrganization(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.inScope(ctx, t, platformScope, "on", func(tx pgx.Tx) {
		for _, table := range organizationOwnedTables() {
			if got := countIn(ctx, t, tx, table); got != 2 {
				t.Errorf("%s: %d rows visible, want 2", table, got)
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE organizations SET name = 'Changed'`)
		if err != nil || tag.RowsAffected() != 2 {
			t.Errorf("%d organizations changed, error %v", tag.RowsAffected(), err)
		}
	})
}

func TestIntegrationOtherPlatformScopeValuesGrantNothing(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.inScope(ctx, t, platformScope, "off", func(tx pgx.Tx) {
		for _, table := range organizationOwnedTables() {
			if got := countIn(ctx, t, tx, table); got != 0 {
				t.Errorf("%s: %d rows visible", table, got)
			}
		}
	})
}

func TestIntegrationRowLevelSecurityIsEnabledAndForcedOnOrganizationData(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	for _, table := range organizationOwnedTables() {
		var enabled, forced bool
		err := f.database.owner.QueryRow(ctx,
			`SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = $1::regclass`, table).Scan(&enabled, &forced)
		if err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		if !enabled || !forced {
			t.Errorf("%s: enabled %v, forced %v", table, enabled, forced)
		}
	}
}

package postgres_test

import (
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"sync"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func TestIntegrationAcceptanceCreatesTheUserAndMembershipAndActivatesTheOrganization(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "first.admin@example.com")
	acceptance := f.acceptanceFor(invitation)

	if err := f.store.AcceptInvitation(f.ctx, acceptance); err != nil {
		t.Fatalf("accept: %v", err)
	}

	found, err := f.store.FindInvitation(f.ctx, hashOf(1))
	if err != nil || found.Usable {
		t.Errorf("invitation after acceptance: %+v, %v", found, err)
	}
	var email, hash, status, role, name, title string
	var step int64
	err = f.pool.QueryRow(f.ctx, `SELECT u.email, u.password_hash, u.last_accepted_second_factor_step,
			m.status, m.organization_role, m.name, m.job_title
		FROM users u JOIN memberships m ON m.user_id = u.id WHERE u.id = $1`, string(invitation.UserID)).
		Scan(&email, &hash, &step, &status, &role, &name, &title)
	if err != nil {
		t.Fatalf("read user: %v", err)
	}
	if email != "first.admin@example.com" || hash != "user-hash" || step != 42 || status != "active" ||
		role != "organization_admin" || name != "Ana Souza" || title != "Secretary" {
		t.Errorf("user %s %s %d, membership %s %s %s %s", email, hash, step, status, role, name, title)
	}
	if got := f.countFor(t, `SELECT count(*) FROM organizations WHERE id = $1 AND status = 'active'`, string(f.organization)); got != 1 {
		t.Errorf("organization not active (%d)", got)
	}
	if got := f.countFor(t, `SELECT count(*) FROM audit_records WHERE action = 'invitation_accepted' AND organization_id = $1`, string(f.organization)); got != 1 {
		t.Errorf("%d acceptance records", got)
	}
}

func TestIntegrationAnInvitationIsAcceptedOnlyOnceEvenUnderRace(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "first.admin@example.com")

	var group sync.WaitGroup
	var mu sync.Mutex
	wins := 0
	for range 6 {
		acceptance := f.acceptanceFor(invitation)
		group.Go(func() {
			if err := f.store.AcceptInvitation(f.ctx, acceptance); err == nil {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		})
	}
	group.Wait()

	if wins != 1 {
		t.Errorf("%d acceptances succeeded", wins)
	}
	if got := f.count(t, `SELECT count(*) FROM memberships`); got != 1 {
		t.Errorf("%d memberships", got)
	}
}

func TestIntegrationAcceptanceRefusesInvitationsThatAreNotUsable(t *testing.T) {
	f := newDirectoryFixture(t)
	revoked := f.invite(t, 1, "a@example.com")
	if err := f.store.RevokeInvitation(f.ctx, revoked.ID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	expired := f.invitationFor(2, "b@example.com")
	expired.CreatedAt = storeNow().Add(-8 * 24 * time.Hour)
	expired.ExpiresAt = storeNow().Add(-24 * time.Hour)
	if err := f.store.CreateFirstAdminInvitation(f.ctx, expired, f.recordFor(expired)); err != nil {
		t.Fatalf("create expired: %v", err)
	}

	for name, invitation := range map[string]directory.NewInvitation{"revoked": revoked, "expired": expired} {
		err := f.store.AcceptInvitation(f.ctx, f.acceptanceFor(invitation))
		if !errors.Is(err, identity.ErrNotFound) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
	if got := f.count(t, `SELECT count(*) FROM memberships`) + f.count(t, `SELECT count(*) FROM users WHERE email LIKE '%@example.com'`); got != 0 {
		t.Errorf("%d rows created by refused acceptances", got)
	}
}

func TestIntegrationAcceptanceExpiresAtTheInstant(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "a@example.com")
	late := f.acceptanceFor(invitation)
	late.AcceptedAt = invitation.ExpiresAt
	if err := f.store.AcceptInvitation(f.ctx, late); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("at expiry: error = %v", err)
	}
	early := f.acceptanceFor(invitation)
	early.AcceptedAt = invitation.ExpiresAt.Add(-time.Nanosecond)
	if err := f.store.AcceptInvitation(f.ctx, early); err != nil {
		t.Errorf("just before expiry: %v", err)
	}
}

func TestIntegrationAcceptanceOfAnEmailThatHasALoginIsRefusedAndLeavesNothingBehind(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "admin@nicfilms.example")

	err := f.store.AcceptInvitation(f.ctx, f.acceptanceFor(invitation))

	if !errors.Is(err, directory.ErrAccountExists) {
		t.Fatalf("error = %v", err)
	}
	found, _ := f.store.FindInvitation(f.ctx, hashOf(1))
	if !found.Usable || f.count(t, `SELECT count(*) FROM memberships`) != 0 {
		t.Error("the refused acceptance left state behind")
	}
}

func TestIntegrationAcceptanceOfAnOrganizationThatIsNotPendingIsRefused(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "a@example.com")
	if _, err := f.pool.Exec(f.ctx, `UPDATE organizations SET status = 'active'`); err != nil {
		t.Fatalf("activate: %v", err)
	}
	err := f.store.AcceptInvitation(f.ctx, f.acceptanceFor(invitation))
	if !errors.Is(err, directory.ErrOrganizationNotPending) || f.count(t, `SELECT count(*) FROM memberships`) != 0 {
		t.Errorf("error = %v", err)
	}
}

func TestIntegrationAMembershipIsNeverOpenedTwiceForTheSameUserAndOrganization(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "a@example.com")
	acceptance := f.acceptanceFor(invitation)
	if err := f.store.AcceptInvitation(f.ctx, acceptance); err != nil {
		t.Fatalf("accept: %v", err)
	}
	_, err := f.pool.Exec(f.ctx, `INSERT INTO memberships (id, user_id, organization_id, name, job_title, organization_role, status, created_at)
		VALUES (gen_random_uuid(), $1, $2, 'Again', '', NULL, 'active', now())`, string(invitation.UserID), string(f.organization))
	requireConstraint(t, err, "memberships_one_open_per_user_organization")
}

func TestIntegrationAPlatformAdminCanNeverHoldAMembership(t *testing.T) {
	f := newDirectoryFixture(t)
	_, err := f.pool.Exec(f.ctx, `INSERT INTO memberships (id, user_id, organization_id, name, job_title, organization_role, status, created_at)
		VALUES (gen_random_uuid(), $1, $2, 'Operator', '', 'organization_admin', 'active', now())`,
		string(f.admin.UserID), string(f.organization))
	requireConstraint(t, err, "platform_admin_holds_no_membership")
	if got := f.count(t, `SELECT count(*) FROM memberships`); got != 0 {
		t.Errorf("%d memberships exist", got)
	}
}

func TestIntegrationAUserWithAMembershipCanNeverBecomeAPlatformAdmin(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "a@example.com")
	if err := f.store.AcceptInvitation(f.ctx, f.acceptanceFor(invitation)); err != nil {
		t.Fatalf("accept: %v", err)
	}
	_, err := f.pool.Exec(f.ctx, `INSERT INTO platform_admins (user_id) VALUES ($1)`, string(invitation.UserID))
	requireConstraint(t, err, "platform_admin_holds_no_membership")
}

func requireConstraint(t *testing.T, err error, name string) {
	t.Helper()
	var failure *pgconn.PgError
	if !errors.As(err, &failure) || failure.ConstraintName != name {
		t.Errorf("error = %v, want constraint %s", err, name)
	}
}

func TestIntegrationAcceptingOneInvitationLeavesOtherOrganizationsAndInvitationsAlone(t *testing.T) {
	f := newDirectoryFixture(t)
	mine := f.invite(t, 1, "a@example.com")
	other := f.newOrganization(t)
	theirs := f.invitationFor(2, "b@example.com")
	theirs.OrganizationID = other
	if err := f.store.CreateFirstAdminInvitation(f.ctx, theirs, f.recordFor(theirs)); err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := f.store.AcceptInvitation(f.ctx, f.acceptanceFor(mine)); err != nil {
		t.Fatalf("accept: %v", err)
	}

	found, err := f.store.FindInvitation(f.ctx, hashOf(2))
	if err != nil || !found.Usable || found.OrganizationID != other {
		t.Errorf("the other invitation: %+v, error %v", found, err)
	}
	if got := f.countFor(t, `SELECT count(*) FROM organizations WHERE id = $1 AND status = 'pending'`, string(other)); got != 1 {
		t.Error("the other organization left Pending")
	}
}

package postgres_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func TestIntegrationInvitationIsStoredWithItsAuditRecordAndFoundByTokenHash(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "first.admin@example.com")

	found, err := f.store.FindInvitation(f.ctx, hashOf(1))

	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if found.ID != invitation.ID || found.OrganizationID != f.organization || found.OrganizationName != "Prefeitura de Exemplo" ||
		found.Email != "first.admin@example.com" || found.Role != directory.RoleOrganizationAdmin ||
		found.UserID != invitation.UserID || found.InvitedByEmail != "admin@nicfilms.example" ||
		!found.ExpiresAt.Equal(invitation.ExpiresAt) || !found.Usable || found.HasProof || found.Staged != nil {
		t.Errorf("found = %+v", found)
	}
	records, err := f.store.PlatformAuditRecords(f.ctx, f.admin.UserID)
	if err != nil || len(records) != 2 {
		t.Fatalf("records %+v, error %v", records, err)
	}
	if records[0].Action != audit.ActionOrganizationAdminInvited && records[1].Action != audit.ActionOrganizationAdminInvited {
		t.Errorf("no invitation record in %+v", records)
	}
}

func TestIntegrationFindInvitationReportsUnknownHashes(t *testing.T) {
	f := newDirectoryFixture(t)
	if _, err := f.store.FindInvitation(f.ctx, hashOf(9)); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("error = %v", err)
	}
}

func TestIntegrationInvitationOfAMissingOrganizationIsRefusedWithoutAnAuditRecord(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invitationFor(1, "a@example.com")
	invitation.OrganizationID = organizations.ID(uuid.NewString())
	err := f.store.CreateFirstAdminInvitation(f.ctx, invitation, f.recordFor(invitation))
	if !errors.Is(err, directory.ErrOrganizationNotFound) {
		t.Errorf("error = %v", err)
	}
	if got := f.count(t, `SELECT count(*) FROM audit_records WHERE action = 'organization_admin_invited'`); got != 0 {
		t.Errorf("%d audit records", got)
	}
}

func TestIntegrationInvitationOfAnActiveOrganizationIsRefused(t *testing.T) {
	f := newDirectoryFixture(t)
	if _, err := f.pool.Exec(f.ctx, `UPDATE organizations SET status = 'active'`); err != nil {
		t.Fatalf("activate: %v", err)
	}
	invitation := f.invitationFor(1, "a@example.com")
	err := f.store.CreateFirstAdminInvitation(f.ctx, invitation, f.recordFor(invitation))
	if !errors.Is(err, directory.ErrOrganizationNotPending) {
		t.Errorf("error = %v", err)
	}
}

func TestIntegrationASecondInvitationWaitsForTheFirstToExpireOrEnd(t *testing.T) {
	f := newDirectoryFixture(t)
	first := f.invite(t, 1, "a@example.com")

	second := f.invitationFor(2, "b@example.com")
	err := f.store.CreateFirstAdminInvitation(f.ctx, second, f.recordFor(second))
	if !errors.Is(err, directory.ErrInvitationStillValid) {
		t.Fatalf("while valid: error = %v", err)
	}

	late := f.invitationFor(3, "b@example.com")
	late.CreatedAt = first.ExpiresAt
	late.ExpiresAt = late.CreatedAt.Add(7 * 24 * time.Hour)
	if err := f.store.CreateFirstAdminInvitation(f.ctx, late, f.recordFor(late)); err != nil {
		t.Fatalf("after expiry: %v", err)
	}
	oneNanosecondEarly := f.invitationFor(4, "c@example.com")
	oneNanosecondEarly.CreatedAt = late.ExpiresAt.Add(-time.Nanosecond)
	err = f.store.CreateFirstAdminInvitation(f.ctx, oneNanosecondEarly, f.recordFor(oneNanosecondEarly))
	if !errors.Is(err, directory.ErrInvitationStillValid) {
		t.Errorf("one tick before expiry: error = %v", err)
	}
}

func TestIntegrationARevokedInvitationStopsWorkingAndAllowsANewOne(t *testing.T) {
	f := newDirectoryFixture(t)
	first := f.invite(t, 1, "a@example.com")

	if err := f.store.RevokeInvitation(f.ctx, first.ID); err != nil {
		t.Fatalf("revoke: %v", err)
	}

	found, err := f.store.FindInvitation(f.ctx, hashOf(1))
	if err != nil || found.Usable {
		t.Errorf("found %+v, error %v", found, err)
	}
	f.invite(t, 2, "a@example.com")
}

func TestIntegrationRevokingLeavesOtherInvitationsAlone(t *testing.T) {
	f := newDirectoryFixture(t)
	other := f.newOrganization(t)
	mine := f.invite(t, 1, "a@example.com")
	theirs := f.invitationFor(2, "b@example.com")
	theirs.OrganizationID = other
	if err := f.store.CreateFirstAdminInvitation(f.ctx, theirs, f.recordFor(theirs)); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := f.store.RevokeInvitation(f.ctx, mine.ID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	found, err := f.store.FindInvitation(f.ctx, hashOf(2))
	if err != nil || !found.Usable {
		t.Errorf("found %+v, error %v", found, err)
	}
}

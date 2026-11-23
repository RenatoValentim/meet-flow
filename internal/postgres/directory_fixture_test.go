package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

func storeNow() time.Time { return time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC) }

type directoryFixture struct {
	ctx          context.Context
	pool         *pgxpool.Pool
	store        *postgres.Store
	admin        identity.NewPlatformAdmin
	organization organizations.ID
}

func newDirectoryFixture(t *testing.T) *directoryFixture {
	t.Helper()
	ctx := context.Background()
	pool := openPool(ctx, t)
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := postgres.NewStore(pool)
	admin := identity.NewPlatformAdmin{
		UserID: identity.UserID(uuid.NewString()), Email: "admin@nicfilms.example",
		PasswordHash: "stored-hash", SealedSecret: []byte("sealed"),
	}
	if err := store.CreateFirstPlatformAdmin(ctx, admin); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	f := &directoryFixture{ctx: ctx, pool: pool, store: store, admin: admin}
	f.organization = f.newOrganization(t)
	return f
}

func (f *directoryFixture) newOrganization(t *testing.T) organizations.ID {
	t.Helper()
	organization := organizations.Organization{
		ID: organizations.ID(uuid.NewString()), Name: "Prefeitura de Exemplo", TimeZone: "America/Sao_Paulo",
		ContactEmail: "contact@exemplo.example", Status: organizations.StatusPending, CreatedAt: storeNow(),
	}
	record := audit.Record{
		ID: uuid.NewString(), Actor: f.admin.UserID, Action: audit.ActionOrganizationCreated,
		OrganizationID: string(organization.ID), OccurredAt: storeNow(),
	}
	if err := f.store.CreateOrganization(f.ctx, organization, record); err != nil {
		t.Fatalf("create organization: %v", err)
	}
	return organization.ID
}

func (f *directoryFixture) invitationFor(seed byte, email identity.Email) directory.NewInvitation {
	return directory.NewInvitation{
		ID: directory.InvitationID(uuid.NewString()), OrganizationID: f.organization, Email: email,
		Role: directory.RoleOrganizationAdmin, TokenHash: hashOf(seed), UserID: identity.UserID(uuid.NewString()),
		InvitedBy: f.admin.UserID, CreatedAt: storeNow(), ExpiresAt: storeNow().Add(7 * 24 * time.Hour),
	}
}

func (f *directoryFixture) recordFor(invitation directory.NewInvitation) audit.Record {
	return audit.Record{
		ID: uuid.NewString(), Actor: f.admin.UserID, Action: audit.ActionOrganizationAdminInvited,
		OrganizationID: string(invitation.OrganizationID), OccurredAt: invitation.CreatedAt,
	}
}

func (f *directoryFixture) invite(t *testing.T, seed byte, email identity.Email) directory.NewInvitation {
	t.Helper()
	invitation := f.invitationFor(seed, email)
	if err := f.store.CreateFirstAdminInvitation(f.ctx, invitation, f.recordFor(invitation)); err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	return invitation
}

func (f *directoryFixture) acceptanceFor(invitation directory.NewInvitation) directory.Acceptance {
	return directory.Acceptance{
		InvitationID: invitation.ID, OrganizationID: invitation.OrganizationID, AcceptedAt: storeNow().Add(time.Hour),
		User: directory.NewUser{
			ID: invitation.UserID, Email: invitation.Email, PasswordHash: "user-hash",
			SealedSecret: []byte("user-sealed"), LastSecondFactorStep: 42,
		},
		Membership: directory.NewMembership{
			ID: directory.MembershipID(uuid.NewString()), Role: directory.RoleOrganizationAdmin,
			Name: "Ana Souza", JobTitle: "Secretary",
		},
		Record: audit.Record{
			ID: uuid.NewString(), Actor: invitation.UserID, Action: audit.ActionInvitationAccepted,
			OrganizationID: string(invitation.OrganizationID), OccurredAt: storeNow().Add(time.Hour),
		},
	}
}

func (f *directoryFixture) count(t *testing.T, query string) int {
	t.Helper()
	var total int
	if err := f.pool.QueryRow(f.ctx, query).Scan(&total); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}
	return total
}

func (f *directoryFixture) countFor(t *testing.T, query, argument string) int {
	t.Helper()
	var total int
	if err := f.pool.QueryRow(f.ctx, query, argument).Scan(&total); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}
	return total
}

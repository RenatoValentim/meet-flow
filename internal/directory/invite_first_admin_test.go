package directory_test

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func TestComponentInviteFirstAdminStoresHashedTokenAndEmailsTheLink(t *testing.T) {
	f := newFixture(t)

	sent, err := f.service.InviteFirstAdmin(context.Background(), platformAdmin, testOrganization, "  First.Admin@Example.com ")

	if err != nil || len(f.issuer.created) != 1 || len(f.mailer.invitations) != 1 {
		t.Fatalf("error %v, created %d, mailed %d", err, len(f.issuer.created), len(f.mailer.invitations))
	}
	stored, message := f.issuer.created[0], f.mailer.invitations[0]
	wantExpiry := testNow().Add(7 * 24 * time.Hour)
	if !sent.ExpiresAt.Equal(wantExpiry) || !stored.ExpiresAt.Equal(wantExpiry) || !message.ExpiresAt.Equal(wantExpiry) {
		t.Errorf("expiry: sent %v stored %v message %v", sent.ExpiresAt, stored.ExpiresAt, message.ExpiresAt)
	}
	if stored.Email != "first.admin@example.com" || message.To != stored.Email || stored.Role != directory.RoleOrganizationAdmin {
		t.Errorf("stored %+v, message %+v", stored, message)
	}
	rawToken, found := strings.CutPrefix(message.Link, testBaseURL+"/invitations/")
	if !found {
		t.Fatalf("link = %q", message.Link)
	}
	token, err := identity.ParseToken(rawToken)
	if err != nil || token.Hash() != stored.TokenHash {
		t.Errorf("the link token does not match the stored hash: %v", err)
	}
	if stored.OrganizationID != testOrganization || stored.ID == "" || stored.UserID == "" || sent.ID != stored.ID {
		t.Errorf("stored %+v, sent %+v", stored, sent)
	}
	if stored.UserID == identity.UserID(stored.ID) || !stored.CreatedAt.Equal(testNow()) || stored.InvitedBy != platformAdmin {
		t.Errorf("identifiers or creator wrong: %+v", stored)
	}
}

func TestComponentInviteFirstAdminLeavesAnAuditRecord(t *testing.T) {
	f := newFixture(t)
	_, err := f.service.InviteFirstAdmin(context.Background(), platformAdmin, testOrganization, "a@example.com")
	if err != nil || len(f.issuer.records) != 1 {
		t.Fatalf("error %v, records %d", err, len(f.issuer.records))
	}
	record := f.issuer.records[0]
	if record.Actor != platformAdmin || record.Action != audit.ActionOrganizationAdminInvited ||
		record.OrganizationID != string(testOrganization) || !record.OccurredAt.Equal(testNow()) || record.ID == "" {
		t.Errorf("record = %+v", record)
	}
}

func TestComponentInviteFirstAdminRefusesAnyoneButAPlatformAdmin(t *testing.T) {
	f := newFixture(t)
	_, err := f.service.InviteFirstAdmin(context.Background(), "someone", testOrganization, "a@example.com")
	if !errors.Is(err, organizations.ErrPlatformAdminRequired) {
		t.Errorf("error = %v", err)
	}
	if len(f.issuer.created) != 0 || len(f.mailer.invitations) != 0 {
		t.Error("something was stored or sent")
	}
}

func TestComponentInviteFirstAdminRefusesAnInvalidEmail(t *testing.T) {
	f := newFixture(t)
	_, err := f.service.InviteFirstAdmin(context.Background(), platformAdmin, testOrganization, "not an email")
	if !errors.Is(err, directory.ErrInvalidInviteeEmail) || len(f.issuer.created) != 0 {
		t.Errorf("error %v, created %d", err, len(f.issuer.created))
	}
}

func TestComponentInviteFirstAdminNeverInvitesAPlatformAdminEmail(t *testing.T) {
	f := newFixture(t)
	_, err := f.service.InviteFirstAdmin(context.Background(), platformAdmin, testOrganization, "NicFilms@example.com")
	if !errors.Is(err, directory.ErrPlatformAdminCannotHoldMembership) {
		t.Errorf("error = %v", err)
	}
	if len(f.issuer.created) != 0 || len(f.mailer.invitations) != 0 {
		t.Error("something was stored or sent")
	}
}

func TestComponentInviteFirstAdminPassesStoreRefusalsThrough(t *testing.T) {
	for _, refusal := range []error{
		directory.ErrOrganizationNotFound, directory.ErrOrganizationNotPending, directory.ErrInvitationStillValid,
	} {
		f := newFixture(t)
		f.issuer.err = refusal
		_, err := f.service.InviteFirstAdmin(context.Background(), platformAdmin, testOrganization, "a@example.com")
		if !errors.Is(err, refusal) || len(f.mailer.invitations) != 0 {
			t.Errorf("error %v, mailed %d, want %v", err, len(f.mailer.invitations), refusal)
		}
	}
}

func TestComponentInviteFirstAdminRevokesTheInvitationWhenTheEmailFails(t *testing.T) {
	f := newFixture(t)
	f.mailer.err = errInfrastructure
	_, err := f.service.InviteFirstAdmin(context.Background(), platformAdmin, testOrganization, "a@example.com")
	if !errors.Is(err, errInfrastructure) || len(f.issuer.revoked) != 1 || f.issuer.revoked[0] != f.issuer.created[0].ID {
		t.Errorf("error %v, revoked %v", err, f.issuer.revoked)
	}
}

func TestComponentInviteFirstAdminReportsARevocationFailureToo(t *testing.T) {
	f := newFixture(t)
	f.mailer.err = errInfrastructure
	f.issuer.revokeErr = errors.New("revoke failed")
	_, err := f.service.InviteFirstAdmin(context.Background(), platformAdmin, testOrganization, "a@example.com")
	if !errors.Is(err, errInfrastructure) || !errors.Is(err, f.issuer.revokeErr) {
		t.Errorf("error = %v", err)
	}
}

func TestComponentInviteFirstAdminReportsInfrastructureFailures(t *testing.T) {
	failures := map[string]func(*fixture){
		"admin check": func(f *fixture) { f.admins.err = errInfrastructure },
		"admin email": func(f *fixture) { f.admins.emailErr = errInfrastructure },
		"store":       func(f *fixture) { f.issuer.err = errInfrastructure },
	}
	for name, arrange := range failures {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			arrange(f)
			f.rebuild()
			_, err := f.service.InviteFirstAdmin(context.Background(), platformAdmin, testOrganization, "a@example.com")
			if !errors.Is(err, errInfrastructure) {
				t.Errorf("error = %v", err)
			}
		})
	}
}

type failAfter struct{ remaining int }

func (r *failAfter) Read(p []byte) (int, error) {
	if r.remaining <= 0 {
		return 0, errInfrastructure
	}
	n, _ := rand.Read(p[:min(len(p), r.remaining)])
	r.remaining -= n
	return n, nil
}

func TestComponentInviteFirstAdminReportsRandomnessFailureAtEveryDraw(t *testing.T) {
	for _, bytes := range []int{0, 32, 48, 64} {
		f := newFixture(t)
		f.service = directory.NewService(directory.Dependencies{
			Clock: &movableClock{testNow()}, Randomness: &failAfter{remaining: bytes}, BaseURL: testBaseURL,
			Admins: f.admins, Mailer: f.mailer, Issuer: f.issuer, Limiter: f.limiter,
		})
		_, err := f.service.InviteFirstAdmin(context.Background(), platformAdmin, testOrganization, "a@example.com")
		if !errors.Is(err, errInfrastructure) || len(f.issuer.created) != 0 {
			t.Errorf("after %d bytes: error %v, created %d", bytes, err, len(f.issuer.created))
		}
	}
}

func TestComponentInviteFirstAdminTreatsAMalformedOrganizationIdentifierAsMissing(t *testing.T) {
	for _, raw := range []string{"", "not-a-uuid", "0b9f1f32-5c0e-4a7f-9d57-3a0d5f4c2a1"} {
		f := newFixture(t)
		_, err := f.service.InviteFirstAdmin(context.Background(), platformAdmin, organizations.ID(raw), "a@example.com")
		if !errors.Is(err, directory.ErrOrganizationNotFound) || len(f.issuer.created) != 0 {
			t.Errorf("%q: error %v, created %d", raw, err, len(f.issuer.created))
		}
	}
}

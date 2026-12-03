package identity_test

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/totp"
)

type fakeHolds struct {
	fakeRecoveries
	admin       bool
	memberships []identity.AdminMembership
	started     []identity.HoldStart
	holdNotices []identity.HoldNoticeMessage
	staged      []byte
}

func (f *fakeHolds) IsOrganizationAdminAnywhere(context.Context, identity.UserID) (bool, error) {
	return f.admin, nil
}

func (f *fakeHolds) StageRecoveryFactor(_ context.Context, _ identity.TokenHash, _ string, sealed []byte) error {
	f.staged = sealed
	return nil
}

func (f *fakeHolds) AdminMemberships(context.Context, identity.UserID, time.Time) ([]identity.AdminMembership, error) {
	return f.memberships, nil
}

func (f *fakeHolds) StartHold(_ context.Context, hold identity.HoldStart) error {
	f.started = append(f.started, hold)
	return nil
}

func (f *fakeHolds) SendHoldNotice(_ context.Context, message identity.HoldNoticeMessage) error {
	f.holdNotices = append(f.holdNotices, message)
	return nil
}

func lostFactorService(t *testing.T, fake *fakeHolds) (*identity.Service, time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	service, err := identity.NewService(context.Background(), identity.Dependencies{
		Clock: fixedClock{now}, Randomness: rand.Reader, Hasher: &countingHasher{}, Secrets: plainSecrets{}, Sealer: plainSecrets{},
		BaseURL: "https://meet.example", Recoveries: fake, RecoveryMail: fake, Holds: fake, LostFactors: fake, PlatformRecovery: notPlatform{},
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return service, now
}

func TestComponentAnAdminWhoLostTheirAppIsHeldInEveryOrganization(t *testing.T) {
	fake := &fakeHolds{fakeRecoveries: fakeRecoveries{completeOK: true, recovery: identity.Recovery{UserID: "user", Email: "a@example.com"}}, admin: true,
		memberships: []identity.AdminMembership{
			{Membership: "m1", Organization: "o1", OrganizationName: "One", Notify: []identity.Email{"peer@example.com", "contact@one.example"}},
			{Membership: "m2", Organization: "o2", OrganizationName: "Two", Notify: []identity.Email{"contact@two.example"}},
		}}
	service, now := lostFactorService(t, fake)
	token := strings.Repeat("A", 43)

	if _, err := service.ReplaceLostFactor(context.Background(), token, "a brand new passphrase 7", "email_code"); !errors.Is(err, identity.ErrAdminNeedsAuthenticator) {
		t.Fatalf("email codes for an admin: %v", err)
	}
	uri, err := service.ReplaceLostFactor(context.Background(), token, "a brand new passphrase 7", "authenticator_app")
	if err != nil || !strings.HasPrefix(uri, "otpauth://") || len(fake.staged) != 20 {
		t.Fatalf("stage: %q, %v", uri, err)
	}
	fake.recovery.StagedSecret, fake.recovery.StagedPassword = fake.staged, "staged-hash"
	if err := service.ConfirmLostFactor(context.Background(), token, "000000"); !errors.Is(err, identity.ErrInvalidSecondFactorCode) || len(fake.started) != 0 {
		t.Fatalf("wrong code: %v", err)
	}
	if err := service.ConfirmLostFactor(context.Background(), token, totp.Code(fake.staged, totp.StepAt(now))); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if len(fake.started) != 2 || !fake.started[0].Until.Equal(now.Add(24*time.Hour)) || fake.started[1].Organization != "o2" {
		t.Fatalf("holds %+v", fake.started)
	}
	if len(fake.holdNotices) != 3 || fake.holdNotices[2].Organization != "Two" ||
		!strings.HasPrefix(fake.holdNotices[0].CancelLink, "https://meet.example/admin-recovery-holds/") {
		t.Fatalf("notices %+v", fake.holdNotices)
	}
	change := fake.completed[0]
	if !change.ReplaceSecret || string(change.SealedSecret) != string(fake.staged) || change.PasswordHash != "staged-hash" {
		t.Fatalf("change %+v", change)
	}
}

func TestComponentAnOrdinaryUserMovesToEmailCodesThroughRecovery(t *testing.T) {
	fake := &fakeHolds{fakeRecoveries: fakeRecoveries{completeOK: true, recovery: identity.Recovery{UserID: "user", Email: "a@example.com"}}}
	service, _ := lostFactorService(t, fake)

	uri, err := service.ReplaceLostFactor(context.Background(), strings.Repeat("A", 43), "a brand new passphrase 7", "email_code")

	if err != nil || uri != "" || len(fake.completed) != 1 || !fake.completed[0].ReplaceSecret || fake.completed[0].SealedSecret != nil {
		t.Fatalf("uri %q, completed %+v, error %v", uri, fake.completed, err)
	}
	if err := service.ConfirmLostFactor(context.Background(), strings.Repeat("A", 43), "1"); !errors.Is(err, identity.ErrNoPendingAuthenticator) {
		t.Fatalf("confirm without staging: %v", err)
	}
	if _, err := service.ReplaceLostFactor(context.Background(), strings.Repeat("A", 43), "a brand new passphrase 7", "sms"); !errors.Is(err, identity.ErrInvalidSecondFactor) {
		t.Fatalf("unknown factor: %v", err)
	}
}

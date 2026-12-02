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

type fakePlatform struct {
	fakeRecoveries
	admin      bool
	createErr  error
	pending    identity.PendingPlatformAdmin
	findErr    error
	staged     []byte
	accepted   bool
	invited    []identity.PlatformAdminInvitation
	links      []identity.PlatformInvitationMessage
	authorized bool
	standing   [2]bool
}

func (f *fakePlatform) IsPlatformAdmin(context.Context, identity.UserID) (bool, error) {
	return f.admin, nil
}

func (f *fakePlatform) UsableOrganizations(context.Context, identity.UserID) ([]identity.OrganizationChoice, error) {
	return nil, nil
}

func (f *fakePlatform) CreatePlatformAdminInvitation(_ context.Context, invitation identity.PlatformAdminInvitation) error {
	f.invited = append(f.invited, invitation)
	return f.createErr
}

func (f *fakePlatform) FindPlatformAdminInvitation(context.Context, identity.TokenHash, time.Time) (identity.PendingPlatformAdmin, error) {
	return f.pending, f.findErr
}

func (f *fakePlatform) StagePlatformAdmin(_ context.Context, _ identity.TokenHash, _ string, sealed []byte) error {
	f.staged = sealed
	return nil
}

func (f *fakePlatform) AcceptPlatformAdmin(context.Context, identity.TokenHash, time.Time, int64, string) (bool, error) {
	return f.accepted, nil
}

func (f *fakePlatform) PlatformAdmins(context.Context) ([]identity.PlatformAdminSummary, error) {
	return []identity.PlatformAdminSummary{{UserID: "u", Email: "a@example.com"}}, nil
}

func (f *fakePlatform) SendPlatformInvitation(_ context.Context, message identity.PlatformInvitationMessage) error {
	f.links = append(f.links, message)
	return nil
}

func (f *fakePlatform) AuthorizePlatformRecovery(context.Context, identity.UserID, identity.UserID, time.Time, string, time.Time) (bool, error) {
	return f.authorized, nil
}

func (f *fakePlatform) PlatformRecoveryStanding(context.Context, identity.UserID, time.Time) (bool, bool, error) {
	return f.standing[0], f.standing[1], nil
}

func platformService(t *testing.T, fake *fakePlatform) (*identity.Service, time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	service, err := identity.NewService(context.Background(), identity.Dependencies{
		Clock: fixedClock{now}, Randomness: rand.Reader, Hasher: &countingHasher{}, Secrets: plainSecrets{}, Sealer: plainSecrets{},
		Access: fake, BaseURL: "https://meet.example", Recoveries: fake, RecoveryMail: fake, Platform: fake, PlatformRecovery: fake,
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return service, now
}

func TestComponentAPlatformAdminInvitesAnotherWhoEnrolsAnAuthenticator(t *testing.T) {
	fake := &fakePlatform{admin: true, accepted: true, pending: identity.PendingPlatformAdmin{Email: "b@example.com", UserID: "new"}}
	service, now := platformService(t, fake)
	session := identity.CurrentSession{UserID: "admin", SecondFactorAt: now}

	if err := service.InvitePlatformAdmin(context.Background(), session, "B@Example.com"); err != nil || len(fake.links) != 1 ||
		fake.invited[0].Email != "b@example.com" || !strings.HasPrefix(fake.links[0].Link, "https://meet.example/platform-admin-invitations/") {
		t.Fatalf("invite: %v, %+v", err, fake.invited)
	}
	token := strings.Repeat("A", 43)
	uri, err := service.SetUpPlatformAdmin(context.Background(), token, "a brand new passphrase 7")
	if err != nil || !strings.HasPrefix(uri, "otpauth://") {
		t.Fatalf("set up: %q, %v", uri, err)
	}
	if err := service.AcceptPlatformAdmin(context.Background(), token, "1"); !errors.Is(err, identity.ErrNoPendingAuthenticator) {
		t.Fatalf("accept before staging: %v", err)
	}
	fake.pending.StagedSecret = fake.staged
	if err := service.AcceptPlatformAdmin(context.Background(), token, "000000"); !errors.Is(err, identity.ErrInvalidSecondFactorCode) {
		t.Fatalf("wrong code: %v", err)
	}
	if err := service.AcceptPlatformAdmin(context.Background(), token, totp.Code(fake.staged, totp.StepAt(now))); err != nil {
		t.Fatalf("accept: %v", err)
	}
	fake.accepted = false
	if err := service.AcceptPlatformAdmin(context.Background(), token, totp.Code(fake.staged, totp.StepAt(now))); !errors.Is(err, identity.ErrInvitationUnavailable) {
		t.Fatalf("raced: %v", err)
	}
	fake.findErr = identity.ErrNotFound
	if _, err := service.SetUpPlatformAdmin(context.Background(), token, "x"); !errors.Is(err, identity.ErrInvitationUnavailable) {
		t.Fatalf("unusable: %v", err)
	}
}

func TestComponentPlatformAdministrationIsRefused(t *testing.T) {
	fake := &fakePlatform{}
	service, now := platformService(t, fake)
	fresh := identity.CurrentSession{UserID: "admin", SecondFactorAt: now}

	if err := service.InvitePlatformAdmin(context.Background(), fresh, "b@example.com"); !errors.Is(err, identity.ErrPlatformAdminRequired) {
		t.Errorf("not a platform admin: %v", err)
	}
	fake.admin = true
	stale := identity.CurrentSession{UserID: "admin", SecondFactorAt: now.Add(-time.Hour)}
	if _, err := service.PlatformAdmins(context.Background(), stale); !errors.Is(err, identity.ErrRecentSecondFactorRequired) {
		t.Errorf("stale: %v", err)
	}
	if err := service.InvitePlatformAdmin(context.Background(), fresh, "nope"); !errors.Is(err, identity.ErrInvalidEmail) {
		t.Errorf("bad email: %v", err)
	}
	fake.createErr = identity.ErrEmailInUse
	if err := service.InvitePlatformAdmin(context.Background(), fresh, "b@example.com"); !errors.Is(err, identity.ErrEmailInUse) {
		t.Errorf("in use: %v", err)
	}
	if admins, err := service.PlatformAdmins(context.Background(), fresh); err != nil || len(admins) != 1 {
		t.Errorf("list: %v", err)
	}
}

func TestComponentPlatformRecoveryNeedsAnotherAdmin(t *testing.T) {
	fake := &fakePlatform{admin: true}
	service, now := platformService(t, fake)
	session := identity.CurrentSession{UserID: "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c", SecondFactorAt: now}

	if err := service.AuthorizePlatformRecovery(context.Background(), session, string(session.UserID)); !errors.Is(err, identity.ErrSelfAuthorization) {
		t.Errorf("self: %v", err)
	}
	if err := service.AuthorizePlatformRecovery(context.Background(), session, "bad"); !errors.Is(err, identity.ErrPlatformAdminNotFound) {
		t.Errorf("bad id: %v", err)
	}
	other := "c9f0f895-fb98-4b91-8f1e-2c3d4e5f6a7b"
	if err := service.AuthorizePlatformRecovery(context.Background(), session, other); !errors.Is(err, identity.ErrPlatformAdminNotFound) {
		t.Errorf("not a platform admin: %v", err)
	}
	fake.authorized = true
	if err := service.AuthorizePlatformRecovery(context.Background(), session, other); err != nil {
		t.Errorf("authorize: %v", err)
	}
	fake.recovery = identity.Recovery{UserID: "u", Email: "a@example.com"}
	fake.standing = [2]bool{true, true}
	if _, err := service.ReplaceLostFactor(context.Background(), strings.Repeat("A", 43), "a brand new passphrase 7", "email_code"); !errors.Is(err, identity.ErrAdminNeedsAuthenticator) {
		t.Errorf("platform admin on email codes: %v", err)
	}
}

type fakeBlocks struct {
	blocks []identity.UserBlock
	err    error
}

func (f *fakeBlocks) SetUserBlock(_ context.Context, block identity.UserBlock) error {
	f.blocks = append(f.blocks, block)
	return f.err
}

func TestComponentAPlatformAdminBlocksAndUnblocksAUser(t *testing.T) {
	blocks := &fakeBlocks{}
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	service, err := identity.NewService(context.Background(), identity.Dependencies{
		Clock: fixedClock{now}, Randomness: rand.Reader, Hasher: &countingHasher{}, Access: &fakePlatform{admin: true}, Blocks: blocks,
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	session := identity.CurrentSession{UserID: "admin", SecondFactorAt: now}

	for _, blocked := range []bool{true, false} {
		if err := service.SetBlock(context.Background(), session, "Pessoa@Example.com", blocked); err != nil {
			t.Fatalf("block %v: %v", blocked, err)
		}
	}
	if len(blocks.blocks) != 2 || !blocks.blocks[0].Blocked || blocks.blocks[1].Blocked || blocks.blocks[0].Email != "pessoa@example.com" ||
		blocks.blocks[0].By != "admin" || blocks.blocks[0].RecordID == "" {
		t.Fatalf("blocks %+v", blocks.blocks)
	}
	if err := service.SetBlock(context.Background(), session, "nope", true); !errors.Is(err, identity.ErrInvalidEmail) {
		t.Errorf("bad email: %v", err)
	}
	blocks.err = identity.ErrSelfBlock
	if err := service.SetBlock(context.Background(), session, "a@example.com", true); !errors.Is(err, identity.ErrSelfBlock) {
		t.Errorf("self: %v", err)
	}
	if err := service.SetBlock(context.Background(), identity.CurrentSession{UserID: "admin"}, "a@example.com", true); !errors.Is(err, identity.ErrRecentSecondFactorRequired) {
		t.Errorf("stale: %v", err)
	}
}

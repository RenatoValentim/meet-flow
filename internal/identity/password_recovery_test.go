package identity_test

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
	"github.com/RenatoValentim/meet-flow/internal/totp"
)

type fakeRecoveries struct {
	credentials identity.Credentials
	findErr     error
	recovery    identity.Recovery
	recoveryErr error
	created     int
	failures    int
	completed   []identity.NewPassword
	completeOK  bool
	links       []identity.RecoveryMessage
	alerts      []identity.SecondFactorAlertMessage
	notices     []identity.PasswordChangedMessage
}

func (f *fakeRecoveries) FindCredentials(context.Context, identity.Email, time.Time) (identity.Credentials, error) {
	return f.credentials, f.findErr
}

func (f *fakeRecoveries) CreateRecovery(context.Context, identity.TokenHash, identity.UserID, time.Time) error {
	f.created++
	return nil
}

func (f *fakeRecoveries) FindRecovery(context.Context, identity.TokenHash, time.Time, int) (identity.Recovery, error) {
	return f.recovery, f.recoveryErr
}

func (f *fakeRecoveries) FailRecovery(context.Context, identity.TokenHash) error {
	f.failures++
	return nil
}

func (f *fakeRecoveries) CompletePasswordRecovery(_ context.Context, change identity.NewPassword) (bool, error) {
	f.completed = append(f.completed, change)
	return f.completeOK, nil
}

func (f *fakeRecoveries) SendRecoveryLink(_ context.Context, message identity.RecoveryMessage) error {
	f.links = append(f.links, message)
	return nil
}

func (f *fakeRecoveries) SendPasswordChanged(_ context.Context, message identity.PasswordChangedMessage) error {
	f.notices = append(f.notices, message)
	return nil
}

func recoveryService(t *testing.T, fake *fakeRecoveries) (*identity.Service, time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	service, err := identity.NewService(context.Background(), identity.Dependencies{
		Clock: fixedClock{now}, Randomness: rand.Reader, Hasher: &countingHasher{}, Secrets: plainSecrets{},
		Credentials: fake, BaseURL: "https://meet.example", Recoveries: fake, RecoveryMail: fake, Limits: noLimits{},
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return service, now
}

func TestComponentARecoveryLinkGoesOnlyToAUserWhoCanLogIn(t *testing.T) {
	fake := &fakeRecoveries{credentials: identity.Credentials{UserID: "user", Email: "pessoa@example.com"}}
	service, _ := recoveryService(t, fake)

	if err := service.RequestRecovery(context.Background(), "Pessoa@Example.com"); err != nil || len(fake.links) != 1 {
		t.Fatalf("error %v, links %d", err, len(fake.links))
	}
	if link := fake.links[0]; !strings.HasPrefix(link.Link, "https://meet.example/password-recovery/") || link.ValidFor != 30*time.Minute {
		t.Fatalf("link %+v", link)
	}
	fake.findErr = identity.ErrNotFound
	for _, email := range []string{"pessoa@example.com", "not an email"} {
		if err := service.RequestRecovery(context.Background(), email); err != nil || len(fake.links) != 1 || fake.created != 1 {
			t.Errorf("%q: error %v, links %d", email, err, len(fake.links))
		}
	}
}

func TestComponentRecoveryNeedsTheCurrentAuthenticator(t *testing.T) {
	secret := []byte("12345678901234567890")
	fake := &fakeRecoveries{completeOK: true, recovery: identity.Recovery{UserID: "user", Email: "pessoa@example.com", SealedSecret: secret}}
	service, now := recoveryService(t, fake)
	token := strings.Repeat("A", 43)

	if err := service.CompleteRecovery(context.Background(), token, "a brand new passphrase 7", "000000"); !errors.Is(err, identity.ErrInvalidSecondFactorCode) || fake.failures != 1 {
		t.Fatalf("wrong code: %v, failures %d", err, fake.failures)
	}
	if err := service.CompleteRecovery(context.Background(), token, "short", totp.Code(secret, totp.StepAt(now))); !errors.Is(err, identity.ErrPasswordTooShort) {
		t.Fatalf("weak password: %v", err)
	}
	if err := service.CompleteRecovery(context.Background(), token, "a brand new passphrase 7", totp.Code(secret, totp.StepAt(now))); err != nil {
		t.Fatalf("complete: %v", err)
	}
	if len(fake.completed) != 1 || fake.completed[0].Step != totp.StepAt(now) || len(fake.notices) != 1 {
		t.Fatalf("completed %+v, notices %d", fake.completed, len(fake.notices))
	}
	fake.completeOK = false
	if err := service.CompleteRecovery(context.Background(), token, "a brand new passphrase 7", totp.Code(secret, totp.StepAt(now))); !errors.Is(err, identity.ErrRecoveryUnavailable) {
		t.Fatalf("raced: %v", err)
	}
}

func TestComponentAnEmailCodeUserRecoversWithTheLinkAlone(t *testing.T) {
	fake := &fakeRecoveries{completeOK: true, recovery: identity.Recovery{UserID: "user", Email: "pessoa@example.com"}}
	service, _ := recoveryService(t, fake)

	_, factor, err := service.ViewRecovery(context.Background(), strings.Repeat("A", 43))
	if err != nil || factor != identity.SecondFactorEmailCode {
		t.Fatalf("view: %q, %v", factor, err)
	}
	if err := service.CompleteRecovery(context.Background(), strings.Repeat("A", 43), "a brand new passphrase 7", ""); err != nil {
		t.Fatalf("complete: %v", err)
	}
}

func TestComponentAnUnusableRecoveryLinkIsRefused(t *testing.T) {
	fake := &fakeRecoveries{recoveryErr: identity.ErrNotFound}
	service, _ := recoveryService(t, fake)

	for _, token := range []string{"bad", strings.Repeat("A", 43)} {
		if _, _, err := service.ViewRecovery(context.Background(), token); !errors.Is(err, identity.ErrRecoveryUnavailable) {
			t.Errorf("%q: %v", token, err)
		}
	}
	fake.recoveryErr = errStore
	if err := service.CompleteRecovery(context.Background(), strings.Repeat("A", 43), "x", ""); !errors.Is(err, errStore) {
		t.Errorf("store failure: %v", err)
	}
}

func (f *fakeRecoveries) SendHoldNotice(context.Context, identity.HoldNoticeMessage) error {
	return nil
}

func (f *fakeRecoveries) SendPlatformInvitation(context.Context, identity.PlatformInvitationMessage) error {
	return nil
}

type notPlatform struct{}

func (notPlatform) AuthorizePlatformRecovery(context.Context, identity.UserID, identity.UserID, time.Time, string, time.Time) (bool, error) {
	return false, nil
}

func (notPlatform) PlatformRecoveryStanding(context.Context, identity.UserID, time.Time) (bool, bool, error) {
	return false, false, nil
}

func (f *fakeRecoveries) SendSecondFactorAlert(_ context.Context, message identity.SecondFactorAlertMessage) error {
	f.alerts = append(f.alerts, message)
	return nil
}

type noLimits struct{}

func (noLimits) Recent(context.Context, ratelimit.Scope, string, time.Time) (ratelimit.Window, error) {
	return ratelimit.Window{}, nil
}

func (noLimits) Record(context.Context, ratelimit.Scope, string, time.Time) error { return nil }

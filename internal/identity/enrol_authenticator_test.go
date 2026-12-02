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

type fakeEnrolments struct {
	pending   []byte
	stageErr  error
	readErr   error
	confirmed bool
	step      int64
}

func (f *fakeEnrolments) StagePendingSecret(_ context.Context, _ identity.UserID, sealed []byte) (identity.Email, error) {
	f.pending = sealed
	return "pessoa@example.com", f.stageErr
}

func (f *fakeEnrolments) PendingSecret(context.Context, identity.UserID) ([]byte, error) {
	return f.pending, f.readErr
}

func (f *fakeEnrolments) ConfirmPendingSecret(_ context.Context, _ identity.UserID, step int64) (bool, error) {
	f.step = step
	return f.confirmed, nil
}

func enrolmentService(t *testing.T, enrolments *fakeEnrolments) (*identity.Service, time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	service, err := identity.NewService(context.Background(), identity.Dependencies{
		Clock: fixedClock{now}, Randomness: rand.Reader, Hasher: &countingHasher{}, Secrets: plainSecrets{},
		Sealer: plainSecrets{}, Enrolments: enrolments,
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return service, now
}

func TestComponentAUserEnrolsAnAuthenticatorWithARecentSecondFactor(t *testing.T) {
	enrolments := &fakeEnrolments{confirmed: true}
	service, now := enrolmentService(t, enrolments)
	session := identity.CurrentSession{UserID: "user", SecondFactorAt: now.Add(-15 * time.Minute)}

	uri, err := service.StartAuthenticatorEnrolment(context.Background(), session)
	if err != nil || !strings.HasPrefix(uri, "otpauth://") || len(enrolments.pending) != 20 {
		t.Fatalf("uri %q, error %v", uri, err)
	}
	if err := service.ConfirmAuthenticatorEnrolment(context.Background(), session, "000000"); !errors.Is(err, identity.ErrInvalidSecondFactorCode) {
		t.Fatalf("wrong code: %v", err)
	}
	code := totp.Code(enrolments.pending, totp.StepAt(now))
	if err := service.ConfirmAuthenticatorEnrolment(context.Background(), session, code); err != nil || enrolments.step != totp.StepAt(now) {
		t.Fatalf("confirm: %v, step %d", err, enrolments.step)
	}
	enrolments.confirmed = false
	if err := service.ConfirmAuthenticatorEnrolment(context.Background(), session, code); !errors.Is(err, identity.ErrNoPendingAuthenticator) {
		t.Fatalf("confirm twice: %v", err)
	}
}

func TestComponentEnrolmentNeedsARecentSecondFactor(t *testing.T) {
	service, now := enrolmentService(t, &fakeEnrolments{})
	stale := identity.CurrentSession{UserID: "user", SecondFactorAt: now.Add(-15*time.Minute - time.Second)}

	if _, err := service.StartAuthenticatorEnrolment(context.Background(), stale); !errors.Is(err, identity.ErrRecentSecondFactorRequired) {
		t.Errorf("start: %v", err)
	}
	if err := service.ConfirmAuthenticatorEnrolment(context.Background(), stale, "1"); !errors.Is(err, identity.ErrRecentSecondFactorRequired) {
		t.Errorf("confirm: %v", err)
	}
}

func TestComponentEnrolmentReportsStoreFailures(t *testing.T) {
	service, now := enrolmentService(t, &fakeEnrolments{stageErr: errStore, readErr: errStore})
	session := identity.CurrentSession{UserID: "user", SecondFactorAt: now}

	if _, err := service.StartAuthenticatorEnrolment(context.Background(), session); !errors.Is(err, errStore) {
		t.Errorf("start: %v", err)
	}
	if err := service.ConfirmAuthenticatorEnrolment(context.Background(), session, "1"); !errors.Is(err, errStore) {
		t.Errorf("confirm: %v", err)
	}
}

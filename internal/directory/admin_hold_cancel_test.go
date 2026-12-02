package directory_test

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

type fakeHoldCancellations struct {
	until     time.Time
	err       error
	cancelled int
}

func (f *fakeHoldCancellations) HoldUntil(context.Context, identity.TokenHash, time.Time) (time.Time, error) {
	return f.until, f.err
}

func (f *fakeHoldCancellations) CancelHold(context.Context, identity.TokenHash, time.Time, string) error {
	f.cancelled++
	return f.err
}

func TestComponentAnAdminRecoveryHoldIsViewedAndCancelledThroughItsLink(t *testing.T) {
	f := newFixture(t)
	holds := &fakeHoldCancellations{until: f.clock.Now().Add(time.Hour)}
	dependencies := f.dependenciesWith(rand.Reader)
	dependencies.Holds = holds
	service := directory.NewService(dependencies)
	token := string(validToken(t))

	if until, err := service.ViewHold(context.Background(), token); err != nil || !until.Equal(holds.until) {
		t.Fatalf("view: %v, %v", until, err)
	}
	if err := service.CancelHold(context.Background(), token); err != nil || holds.cancelled != 1 {
		t.Fatalf("cancel: %v", err)
	}
	holds.err = identity.ErrNotFound
	for _, raw := range []string{token, "bad"} {
		if _, err := service.ViewHold(context.Background(), raw); !errors.Is(err, directory.ErrHoldUnavailable) {
			t.Errorf("view %q: %v", raw, err)
		}
		if err := service.CancelHold(context.Background(), raw); !errors.Is(err, directory.ErrHoldUnavailable) {
			t.Errorf("cancel %q: %v", raw, err)
		}
	}
	holds.err = errInfrastructure
	if err := service.CancelHold(context.Background(), token); !errors.Is(err, errInfrastructure) {
		t.Errorf("store failure: %v", err)
	}
}

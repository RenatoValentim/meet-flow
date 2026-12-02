package identity_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/passwordhash"
	"github.com/RenatoValentim/meet-flow/internal/pgtest"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
	"github.com/RenatoValentim/meet-flow/internal/secretbox"
	"github.com/RenatoValentim/meet-flow/internal/totp"
)

func TestMain(m *testing.M) {
	os.Exit(pgtest.Main(m))
}

type realModule struct {
	service *identity.Service
	secret  []byte
	now     time.Time
}

const (
	moduleEmail    = "admin@nicfilms.example"
	modulePassword = "a long enough passphrase"
)

func newRealModule(ctx context.Context, t *testing.T) realModule {
	t.Helper()
	pool, err := pgxpool.New(ctx, pgtest.Database(t))
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := postgres.NewStore(pool)
	box, err := secretbox.New(bytes.Repeat([]byte{9}, secretbox.KeySize), rand.Reader)
	if err != nil {
		t.Fatalf("new box: %v", err)
	}
	hasher := passwordhash.New(2, rand.Reader)
	uri, err := identity.CreateFirstPlatformAdmin(ctx, identity.FirstPlatformAdminDependencies{
		Randomness: rand.Reader, Hasher: hasher, Secrets: box, Admins: store,
	}, moduleEmail, modulePassword)
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	service, err := identity.NewService(ctx, identity.Dependencies{
		Clock: fixedClock{now}, Randomness: rand.Reader, Hasher: hasher, Secrets: box,
		Credentials: store, Attempts: store, Sessions: store, Access: store, Limits: store,
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return realModule{service: service, secret: secretOf(t, uri), now: now}
}

func secretOf(t *testing.T, uri string) []byte {
	t.Helper()
	parsed, err := url.Parse(uri)
	if err != nil {
		t.Fatalf("parse uri: %v", err)
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(parsed.Query().Get("secret"))
	if err != nil {
		t.Fatalf("decode secret: %v", err)
	}
	return secret
}

func TestComponentOneCodeSubmittedConcurrentlyOpensOneSession(t *testing.T) {
	ctx := context.Background()
	module := newRealModule(ctx, t)
	code := totp.Code(module.secret, totp.StepAt(module.now))

	attempts := make([]string, 6)
	for i := range attempts {
		issued, err := module.service.BeginLogin(ctx, moduleEmail, modulePassword)
		if err != nil {
			t.Fatalf("begin login: %v", err)
		}
		attempts[i] = string(issued.Token)
	}

	var sessions atomic.Int32
	var group sync.WaitGroup
	for _, attempt := range attempts {
		group.Go(func() {
			if _, err := module.service.CompleteLogin(ctx, attempt, code); err == nil {
				sessions.Add(1)
			}
		})
	}
	group.Wait()

	if sessions.Load() != 1 {
		t.Fatalf("sessions = %d, want 1", sessions.Load())
	}
}

func TestComponentConcurrentGuessesCannotExceedTheTryLimit(t *testing.T) {
	ctx := context.Background()
	module := newRealModule(ctx, t)
	issued, err := module.service.BeginLogin(ctx, moduleEmail, modulePassword)
	if err != nil {
		t.Fatalf("begin login: %v", err)
	}
	wrong := "000000"
	if totp.Code(module.secret, totp.StepAt(module.now)) == wrong {
		wrong = "000001"
	}

	var evaluated atomic.Int32
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			_, err := module.service.CompleteLogin(ctx, string(issued.Token), wrong)
			if errors.Is(err, identity.ErrInvalidSecondFactorCode) {
				evaluated.Add(1)
			}
		})
	}
	group.Wait()

	if evaluated.Load() > 4 {
		t.Fatalf("%d guesses were evaluated as retryable, want at most 4", evaluated.Load())
	}
	right := totp.Code(module.secret, totp.StepAt(module.now))
	if _, err := module.service.CompleteLogin(ctx, string(issued.Token), right); !errors.Is(err, identity.ErrLoginAttemptEnded) {
		t.Fatalf("right code after the limit: %v", err)
	}
}

func TestComponentSecretIsUnreadableWithAnotherKey(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, pgtest.Database(t))
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := postgres.NewStore(pool)
	box, err := secretbox.New(bytes.Repeat([]byte{1}, secretbox.KeySize), rand.Reader)
	if err != nil {
		t.Fatalf("new box: %v", err)
	}
	other, err := secretbox.New(bytes.Repeat([]byte{2}, secretbox.KeySize), rand.Reader)
	if err != nil {
		t.Fatalf("new box: %v", err)
	}
	hasher := passwordhash.New(1, rand.Reader)
	if _, err := identity.CreateFirstPlatformAdmin(ctx, identity.FirstPlatformAdminDependencies{
		Randomness: rand.Reader, Hasher: hasher, Secrets: box, Admins: store,
	}, moduleEmail, modulePassword); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	service, err := identity.NewService(ctx, identity.Dependencies{
		Clock: fixedClock{now}, Randomness: rand.Reader, Hasher: hasher, Secrets: other,
		Credentials: store, Attempts: store, Sessions: store, Access: store, Limits: store,
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	issued, err := service.BeginLogin(ctx, moduleEmail, modulePassword)
	if err != nil {
		t.Fatalf("begin login: %v", err)
	}

	_, err = service.CompleteLogin(ctx, string(issued.Token), "123456")

	if !errors.Is(err, secretbox.ErrCannotOpen) {
		t.Fatalf("error = %v", err)
	}
}

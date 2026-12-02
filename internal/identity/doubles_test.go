package identity_test

import (
	"context"

	"crypto/rand"
	"errors"
	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

var errStore = errors.New("store failure")

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type countingHasher struct {
	verifications atomic.Int32
	hashErr       error
	verifyErr     error
	matches       bool
}

func (h *countingHasher) Hash(context.Context, string) (string, error) {
	return "decoy-hash", h.hashErr
}

func (h *countingHasher) Verify(context.Context, string, string) (bool, error) {
	h.verifications.Add(1)
	return h.matches, h.verifyErr
}

type plainSecrets struct{ err error }

func (s plainSecrets) Open(sealed, _ []byte) ([]byte, error) { return sealed, s.err }

func (s plainSecrets) Seal(plaintext, _ []byte) ([]byte, error) { return plaintext, s.err }

type stubStore struct {
	recentFailures int
	windowStarts   map[ratelimit.Scope]time.Time
	recorded       int
	attempt        identity.NewLoginAttempt
	loginCodes     []identity.LoginCodeMessage
	mailErr        error
	credentials    identity.Credentials
	findErr        error
	createErr      error
	claim          identity.ClaimedTry
	claimErr       error
	accepted       bool
	acceptErr      error
	deleteErr      error
	promoted       bool
	promoteErr     error
	session        identity.CurrentSession
	sessionErr     error
	ended          bool
	endErr         error
	notAdmin       bool
	choices        []identity.OrganizationChoice
	accessErr      error
	started        identity.StartedSession
	chosen         bool
	chooseErr      error
}

func (s *stubStore) FindCredentials(context.Context, identity.Email, time.Time) (identity.Credentials, error) {
	return s.credentials, s.findErr
}

func (s *stubStore) CreateLoginAttempt(_ context.Context, attempt identity.NewLoginAttempt) error {
	s.attempt = attempt
	return s.createErr
}

func (s *stubStore) SendLoginCode(_ context.Context, message identity.LoginCodeMessage) error {
	s.loginCodes = append(s.loginCodes, message)
	return s.mailErr
}

func (s *stubStore) ClaimSecondFactorTry(context.Context, identity.TokenHash, time.Time, int) (identity.ClaimedTry, error) {
	return s.claim, s.claimErr
}

func (s *stubStore) AcceptSecondFactorStep(context.Context, identity.UserID, int64) (bool, error) {
	return s.accepted, s.acceptErr
}

func (s *stubStore) DeleteLoginAttempt(context.Context, identity.TokenHash) error {
	return s.deleteErr
}

func (s *stubStore) PromoteLoginAttempt(
	_ context.Context, _, _ identity.TokenHash, _ time.Time, started identity.StartedSession,
) (bool, error) {
	s.started = started
	return s.promoted, s.promoteErr
}

func (s *stubStore) SetActiveOrganization(
	context.Context, identity.TokenHash, identity.UserID, identity.OrganizationID, time.Time,
) (bool, error) {
	return s.chosen, s.chooseErr
}

func (s *stubStore) IsPlatformAdmin(context.Context, identity.UserID) (bool, error) {
	return !s.notAdmin, s.accessErr
}

func (s *stubStore) UsableOrganizations(context.Context, identity.UserID) ([]identity.OrganizationChoice, error) {
	return s.choices, s.accessErr
}

func (s *stubStore) FindActiveSession(context.Context, identity.TokenHash, time.Time) (identity.CurrentSession, error) {
	return s.session, s.sessionErr
}

func (s *stubStore) DeleteActiveSession(context.Context, identity.TokenHash, time.Time) (bool, error) {
	return s.ended, s.endErr
}

type serviceFixture struct {
	service *identity.Service
	hasher  *countingHasher
	store   *stubStore
	now     time.Time
	secret  []byte
}

func newFixture(t *testing.T, randomness io.Reader, secrets plainSecrets) serviceFixture {
	t.Helper()
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	secret := []byte("12345678901234567890")
	hasher := &countingHasher{matches: true}
	store := &stubStore{
		credentials: identity.Credentials{UserID: "user", PasswordHash: "stored"},
		claim:       identity.ClaimedTry{UserID: "user", SealedSecret: secret, TriesUsed: 1},
		accepted:    true,
		promoted:    true,
		ended:       true,
	}
	service, err := identity.NewService(context.Background(), identity.Dependencies{
		Clock: fixedClock{now}, Randomness: randomness, Hasher: hasher, Secrets: secrets,
		Credentials: store, Attempts: store, Sessions: store, Access: store, Mailer: store, Limits: store, RecoveryMail: &fakeRecoveries{},
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return serviceFixture{service: service, hasher: hasher, store: store, now: now, secret: secret}
}

func validToken(t *testing.T, f serviceFixture) string {
	t.Helper()
	issued, err := f.service.BeginLogin(context.Background(), "admin@nicfilms.example", "long enough")
	if err != nil {
		t.Fatalf("begin login: %v", err)
	}
	return string(issued.Token)
}

type brokenRandomness struct{}

func (brokenRandomness) Read([]byte) (int, error) { return 0, errStore }

type oneReadThenBroken struct {
	reads atomic.Int32
}

func (r *oneReadThenBroken) Read(p []byte) (int, error) {
	if r.reads.Add(1) > 1 {
		return 0, errStore
	}
	return rand.Read(p)
}

type adminCreator struct {
	err    error
	stored identity.NewPlatformAdmin
}

func (c *adminCreator) CreateFirstPlatformAdmin(_ context.Context, admin identity.NewPlatformAdmin) error {
	c.stored = admin
	return c.err
}

func (s *stubStore) Recent(_ context.Context, scope ratelimit.Scope, _ string, since time.Time) (ratelimit.Window, error) {
	if s.windowStarts == nil {
		s.windowStarts = map[ratelimit.Scope]time.Time{}
	}
	s.windowStarts[scope] = since
	return ratelimit.Window{Count: s.recentFailures}, nil
}

func (s *stubStore) Record(context.Context, ratelimit.Scope, string, time.Time) error {
	s.recorded++
	return nil
}

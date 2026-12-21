package directory_test

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

var (
	errInfrastructure = errors.New("infrastructure failure")
)

const (
	testBaseURL                       = "https://meet.example"
	platformAdmin    identity.UserID  = "platform-admin"
	testOrganization organizations.ID = "0b9f1f32-5c0e-4a7f-9d57-3a0d5f4c2a11"
)

type movableClock struct{ now time.Time }

func (c *movableClock) Now() time.Time { return c.now }

func (c *movableClock) advance(by time.Duration) { c.now = c.now.Add(by) }

type stubAdmins struct {
	admins      map[identity.UserID]bool
	adminEmails map[identity.Email]bool
	err         error
	emailErr    error
}

func (s stubAdmins) IsPlatformAdmin(_ context.Context, user identity.UserID) (bool, error) {
	return s.admins[user], s.err
}

func (s stubAdmins) IsPlatformAdminEmail(_ context.Context, email identity.Email) (bool, error) {
	return s.adminEmails[email], s.emailErr
}

type recordingMailer struct {
	invitations []directory.InvitationMessage
	codes       []directory.EmailCodeMessage
	notices     []directory.AssignmentNoticeMessage
	err         error
}

func (m *recordingMailer) SendAssignmentNotice(_ context.Context, message directory.AssignmentNoticeMessage) error {
	m.notices = append(m.notices, message)
	return m.err
}

func (m *recordingMailer) SendEmailCode(_ context.Context, message directory.EmailCodeMessage) error {
	if m.err != nil {
		return m.err
	}
	m.codes = append(m.codes, message)
	return nil
}

func (m *recordingMailer) SendInvitation(_ context.Context, message directory.InvitationMessage) error {
	if m.err != nil {
		return m.err
	}
	m.invitations = append(m.invitations, message)
	return nil
}

type fakeIssuer struct {
	created   []directory.NewInvitation
	records   []audit.Record
	revoked   []directory.InvitationID
	err       error
	revokeErr error
}

func (f *fakeIssuer) CreateFirstAdminInvitation(
	_ context.Context, invitation directory.NewInvitation, record audit.Record,
) error {
	if f.err != nil {
		return f.err
	}
	f.created = append(f.created, invitation)
	f.records = append(f.records, record)
	return nil
}

func (f *fakeIssuer) RevokeInvitation(_ context.Context, id directory.InvitationID) error {
	f.revoked = append(f.revoked, id)
	return f.revokeErr
}

type fixture struct {
	service  *directory.Service
	admins   stubAdmins
	mailer   *recordingMailer
	issuer   *fakeIssuer
	finder   *fakeFinder
	limiter  *fakeLimiter
	clock    *movableClock
	codes    *fakeCodes
	accounts *stubAccounts
	hasher   *stubHasher
	secrets  *plainSecrets
	stager   *fakeStager
	acceptor *fakeAcceptor
	sessions *fakeSessions
	members  *fakeMembers
	logins   *fakeLogins
	people   *fakePeople
}

const testClient = "203.0.113.9"

func (f *fixture) addInvitation(token identity.Token, invitation directory.StoredInvitation) {
	f.finder.byHash[token.Hash()] = invitation
}

func validToken(t *testing.T) identity.Token {
	t.Helper()
	token, err := identity.GenerateToken(rand.Reader)
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	return token
}

func liveInvitation() directory.StoredInvitation {
	return directory.StoredInvitation{
		ID: "invitation-1", OrganizationID: testOrganization, OrganizationName: "Prefeitura de Exemplo",
		Email: "first.admin@example.com", Role: directory.RoleOrganizationAdmin, UserID: "user-1",
		InvitedByEmail: "nicfilms@example.com", ExpiresAt: testNow().Add(24 * time.Hour), Usable: true,
	}
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		admins: stubAdmins{
			admins:      map[identity.UserID]bool{platformAdmin: true},
			adminEmails: map[identity.Email]bool{"nicfilms@example.com": true},
		},
		mailer:   &recordingMailer{},
		issuer:   &fakeIssuer{},
		finder:   &fakeFinder{byHash: map[identity.TokenHash]directory.StoredInvitation{}},
		limiter:  &fakeLimiter{},
		clock:    &movableClock{now: testNow()},
		codes:    &fakeCodes{},
		accounts: &stubAccounts{},
		hasher:   &stubHasher{},
		secrets:  &plainSecrets{},
		stager:   &fakeStager{},
		acceptor: &fakeAcceptor{},
		sessions: &fakeSessions{},
		members:  &fakeMembers{},
		logins:   &fakeLogins{},
		people:   &fakePeople{actor: directory.Actor{OrganizationAdmin: true}},
	}
	f.rebuild()
	return f
}

func (f *fixture) rebuild() {
	f.service = directory.NewService(f.dependenciesWith(rand.Reader))
}

func (f *fixture) dependenciesWith(randomness io.Reader) directory.Dependencies {
	return directory.Dependencies{
		Clock:      f.clock,
		Randomness: randomness,
		BaseURL:    testBaseURL,
		Admins:     f.admins,
		Mailer:     f.mailer,
		Issuer:     f.issuer,
		Finder:     f.finder,
		Limiter:    f.limiter,
		Codes:      f.codes,
		Accounts:   f.accounts,
		Hasher:     f.hasher,
		Sealer:     f.secrets,
		Opener:     f.secrets,
		Stager:     f.stager,
		Acceptor:   f.acceptor,
		Sessions:   f.sessions,

		OrganizationAdmins: f.members,
		Members:            f.members,
		Logins:             f.logins,
		Actors:             f.people,
		Assignments:        f.people,
		Profiles:           f.people,
		Roles:              f.people,
		Lifecycle:          f.people,
	}
}

func testNow() time.Time { return time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC) }

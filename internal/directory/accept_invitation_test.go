package directory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/totp"
)

func authenticatorSecret() []byte { return []byte("12345678901234567890") }

func (f *fixture) stagedToken(t *testing.T) (identity.Token, identity.Token) {
	t.Helper()
	token, proof := validToken(t), validToken(t)
	invitation := liveInvitation()
	invitation.ProofHash, invitation.HasProof = proof.Hash(), true
	invitation.Staged = &directory.StagedCredentials{
		Name: "Ana Souza", JobTitle: "Secretary", PasswordHash: "stored-hash", SealedSecret: authenticatorSecret(),
	}
	f.addInvitation(token, invitation)
	return token, proof
}

func (f *fixture) authenticatorCode() string {
	return totp.Code(authenticatorSecret(), totp.StepAt(f.clock.Now()))
}

func TestComponentAcceptCreatesTheUserTheMembershipAndTheAuditRecord(t *testing.T) {
	f := newFixture(t)
	token, proof := f.stagedToken(t)

	_, err := f.service.Accept(context.Background(), testClient, string(token), string(proof), f.authenticatorCode())

	if err != nil || len(f.acceptor.accepted) != 1 {
		t.Fatalf("error %v, accepted %d", err, len(f.acceptor.accepted))
	}
	got := f.acceptor.accepted[0]
	wantUser := directory.NewUser{
		ID: "user-1", Email: "first.admin@example.com", PasswordHash: "stored-hash",
		SealedSecret: authenticatorSecret(), LastSecondFactorStep: totp.StepAt(testNow()),
	}
	if got.InvitationID != "invitation-1" || got.OrganizationID != testOrganization || !got.AcceptedAt.Equal(testNow()) {
		t.Errorf("acceptance = %+v", got)
	}
	if got.User.ID != wantUser.ID || got.User.Email != wantUser.Email || got.User.PasswordHash != wantUser.PasswordHash ||
		string(got.User.SealedSecret) != string(wantUser.SealedSecret) || got.User.LastSecondFactorStep != wantUser.LastSecondFactorStep {
		t.Errorf("user = %+v", got.User)
	}
	membership := got.Membership
	if membership.ID == "" || membership.Role != directory.RoleOrganizationAdmin ||
		membership.Name != "Ana Souza" || membership.JobTitle != "Secretary" {
		t.Errorf("membership = %+v", membership)
	}
	record := got.Record
	if record.ID == "" || record.Actor != "user-1" || record.Action != audit.ActionInvitationAccepted ||
		record.OrganizationID != string(testOrganization) || !record.OccurredAt.Equal(testNow()) {
		t.Errorf("record = %+v", record)
	}
	if string(membership.ID) == record.ID {
		t.Error("membership and audit record share an identifier")
	}
}

func TestComponentAcceptRefusesAMatchingProofTheInvitationDoesNotHold(t *testing.T) {
	f := newFixture(t)
	token, proof := validToken(t), validToken(t)
	invitation := liveInvitation()
	invitation.ProofHash, invitation.HasProof = proof.Hash(), false
	f.addInvitation(token, invitation)

	_, err := f.service.Accept(context.Background(), testClient, string(token), string(proof), f.authenticatorCode())

	if !errors.Is(err, directory.ErrProofInvalid) {
		t.Fatalf("error %v, want %v", err, directory.ErrProofInvalid)
	}
}

func TestComponentAcceptRequiresTheProofAndStagedCredentials(t *testing.T) {
	f := newFixture(t)
	token, proof := f.stagedToken(t)
	unstaged, unstagedProof := f.verifiedToken(t)

	_, wrong := f.stagedToken(t)
	cases := map[string]struct {
		token, proof string
		want         error
	}{
		"wrong proof":  {string(token), string(wrong), directory.ErrProofInvalid},
		"no proof":     {string(token), "", directory.ErrProofInvalid},
		"not set up":   {string(unstaged), string(unstagedProof), directory.ErrAccountNotSetUp},
		"unknown link": {string(validToken(t)), string(proof), directory.ErrInvitationUnavailable},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := f.service.Accept(context.Background(), testClient, test.token, test.proof, f.authenticatorCode())
			if !errors.Is(err, test.want) || len(f.acceptor.accepted) != 0 {
				t.Errorf("error %v, accepted %d", err, len(f.acceptor.accepted))
			}
		})
	}
}

func TestComponentAcceptRefusesAWrongAuthenticatorCodeAndCountsIt(t *testing.T) {
	f := newFixture(t)
	token, proof := f.stagedToken(t)
	right := f.authenticatorCode()
	wrong := "000000"
	if wrong == right {
		wrong = "111111"
	}

	_, err := f.service.Accept(context.Background(), testClient, string(token), string(proof), wrong)

	if !errors.Is(err, directory.ErrAuthenticatorCodeInvalid) || len(f.acceptor.accepted) != 0 {
		t.Errorf("error %v, accepted %d", err, len(f.acceptor.accepted))
	}
	if got := f.limiter.count(directory.ScopeInvitationFailure, testClient); got != 1 {
		t.Errorf("failures counted = %d", got)
	}
}

func TestComponentAcceptToleratesOneTimeStepOfClockDrift(t *testing.T) {
	f := newFixture(t)
	token, proof := f.stagedToken(t)
	code := totp.Code(authenticatorSecret(), totp.StepAt(f.clock.Now())-1)
	if _, err := f.service.Accept(context.Background(), testClient, string(token), string(proof), code); err != nil {
		t.Errorf("error = %v", err)
	}
	if got := f.acceptor.accepted[0].User.LastSecondFactorStep; got != totp.StepAt(testNow())-1 {
		t.Errorf("last accepted step = %d", got)
	}
}

func TestComponentAcceptPassesStoreRefusalsThrough(t *testing.T) {
	cases := map[error]error{
		identity.ErrNotFound:                           directory.ErrInvitationUnavailable,
		directory.ErrAccountExists:                     directory.ErrAccountExists,
		directory.ErrPlatformAdminCannotHoldMembership: directory.ErrPlatformAdminCannotHoldMembership,
		directory.ErrOrganizationNotPending:            directory.ErrOrganizationNotPending,
		errInfrastructure:                              errInfrastructure,
	}
	for refusal, want := range cases {
		f := newFixture(t)
		token, proof := f.stagedToken(t)
		f.acceptor.err = refusal
		_, err := f.service.Accept(context.Background(), testClient, string(token), string(proof), f.authenticatorCode())
		if !errors.Is(err, want) {
			t.Errorf("store said %v: error = %v, want %v", refusal, err, want)
		}
	}
}

func TestComponentAcceptRefusesAnExpiredInvitation(t *testing.T) {
	f := newFixture(t)
	token, proof := f.stagedToken(t)
	f.clock.advance(24 * time.Hour)
	_, err := f.service.Accept(context.Background(), testClient, string(token), string(proof), f.authenticatorCode())
	if !errors.Is(err, directory.ErrInvitationExpired) {
		t.Errorf("error = %v", err)
	}
}

func TestComponentAcceptReportsInfrastructureFailures(t *testing.T) {
	t.Run("opener", func(t *testing.T) {
		f := newFixture(t)
		token, proof := f.stagedToken(t)
		f.secrets.openErr = errInfrastructure
		_, err := f.service.Accept(context.Background(), testClient, string(token), string(proof), f.authenticatorCode())
		if !errors.Is(err, errInfrastructure) {
			t.Errorf("error = %v", err)
		}
	})
	for _, bytes := range []int{0, 16} {
		f := newFixture(t)
		token, proof := f.stagedToken(t)
		f.service = directory.NewService(f.dependenciesWith(&failAfter{remaining: bytes}))
		_, err := f.service.Accept(context.Background(), testClient, string(token), string(proof), f.authenticatorCode())
		if !errors.Is(err, errInfrastructure) || len(f.acceptor.accepted) != 0 {
			t.Errorf("after %d bytes: error %v, accepted %d", bytes, err, len(f.acceptor.accepted))
		}
	}
}

func TestComponentAcceptStartsTheSessionOfTheNewUserAndRefusalsStartNone(t *testing.T) {
	f := newFixture(t)
	token, proof := f.stagedToken(t)
	wrong := "000000"

	_, refused := f.service.Accept(context.Background(), testClient, string(token), string(proof), wrong)
	started := len(f.sessions.started)
	session, err := f.service.Accept(context.Background(), testClient, string(token), string(proof), f.authenticatorCode())

	if refused == nil || started != 0 || err != nil || session.Token != "session-of-user-1" || len(f.sessions.started) != 1 {
		t.Fatalf("refusal %v, started before %d, session %+v (%v), started %v", refused, started, session, err, f.sessions.started)
	}
}

func TestComponentAcceptReportsASessionThatCannotStart(t *testing.T) {
	f := newFixture(t)
	f.sessions.err = errors.New("disk")
	token, proof := f.stagedToken(t)

	_, err := f.service.Accept(context.Background(), testClient, string(token), string(proof), f.authenticatorCode())

	if !errors.Is(err, f.sessions.err) {
		t.Fatalf("error %v", err)
	}
}

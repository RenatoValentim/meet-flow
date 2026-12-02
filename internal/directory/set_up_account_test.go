package directory_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const goodPassword = "correct horse battery"

func goodAccount() directory.AccountInput {
	return directory.AccountInput{Name: "  Ana Souza ", JobTitle: " Secretary ", Password: goodPassword}
}

func (f *fixture) verifiedToken(t *testing.T) (identity.Token, identity.Token) {
	t.Helper()
	token, proof := validToken(t), validToken(t)
	invitation := liveInvitation()
	invitation.ProofHash, invitation.HasProof = proof.Hash(), true
	f.addInvitation(token, invitation)
	return token, proof
}

func TestComponentSetUpAccountStagesHashedPasswordAndSealedSecretAndReturnsTheAuthenticatorURI(t *testing.T) {
	f := newFixture(t)
	token, proof := f.verifiedToken(t)

	uri, err := f.service.SetUpAccount(context.Background(), testClient, string(token), string(proof), goodAccount())

	if err != nil || len(f.stager.staged) != 1 {
		t.Fatalf("error %v, staged %d", err, len(f.stager.staged))
	}
	staged := f.stager.staged[0]
	if staged.id != "invitation-1" || staged.credentials.Name != "Ana Souza" || staged.credentials.JobTitle != "Secretary" ||
		staged.credentials.PasswordHash != "hash:"+goodPassword || len(staged.credentials.SealedSecret) != 20 {
		t.Errorf("staged = %+v", staged)
	}
	parsed, err := url.Parse(uri)
	if err != nil || parsed.Scheme != "otpauth" || !strings.Contains(parsed.Path, "first.admin@example.com") ||
		parsed.Query().Get("secret") == "" {
		t.Errorf("uri %q, error %v", uri, err)
	}
}

func TestComponentSetUpAccountAllowsAnEmptyJobTitle(t *testing.T) {
	f := newFixture(t)
	token, proof := f.verifiedToken(t)
	input := goodAccount()
	input.JobTitle = "   "
	if _, err := f.service.SetUpAccount(context.Background(), testClient, string(token), string(proof), input); err != nil {
		t.Errorf("error = %v", err)
	}
}

func TestComponentSetUpAccountRequiresTheProofOfTheEmailCode(t *testing.T) {
	f := newFixture(t)
	token, proof := f.verifiedToken(t)
	unverified := validToken(t)
	f.addInvitation(unverified, liveInvitation())
	cases := map[string][2]string{
		"wrong proof":           {string(token), string(validToken(t))},
		"malformed proof":       {string(token), "nope"},
		"empty proof":           {string(token), ""},
		"proof of other step":   {string(token), string(token)},
		"invitation not proven": {string(unverified), string(proof)},
	}
	for name, given := range cases {
		t.Run(name, func(t *testing.T) {
			before := f.limiter.count(directory.ScopeInvitationFailure, testClient)
			_, err := f.service.SetUpAccount(context.Background(), testClient, given[0], given[1], goodAccount())
			if !errors.Is(err, directory.ErrProofInvalid) || len(f.stager.staged) != 0 {
				t.Errorf("error %v, staged %d", err, len(f.stager.staged))
			}
			if got := f.limiter.count(directory.ScopeInvitationFailure, testClient); got != before+1 {
				t.Errorf("failures went from %d to %d", before, got)
			}
		})
	}
}

func TestComponentSetUpAccountRefusesBadInputWithoutStaging(t *testing.T) {
	cases := map[string]struct {
		change func(*directory.AccountInput)
		want   error
	}{
		"short password":      {func(i *directory.AccountInput) { i.Password = "short" }, identity.ErrPasswordTooShort},
		"well known password": {func(i *directory.AccountInput) { i.Password = "password123" }, identity.ErrPasswordTooWellKnown},
		"empty name":          {func(i *directory.AccountInput) { i.Name = "  " }, directory.ErrInvalidName},
		"long name":           {func(i *directory.AccountInput) { i.Name = strings.Repeat("a", 121) }, directory.ErrInvalidName},
		"long job title":      {func(i *directory.AccountInput) { i.JobTitle = strings.Repeat("a", 121) }, directory.ErrInvalidJobTitle},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			token, proof := f.verifiedToken(t)
			input := goodAccount()
			test.change(&input)
			_, err := f.service.SetUpAccount(context.Background(), testClient, string(token), string(proof), input)
			if !errors.Is(err, test.want) || len(f.stager.staged) != 0 {
				t.Errorf("error %v, staged %d", err, len(f.stager.staged))
			}
			if f.limiter.count(directory.ScopeInvitationFailure, testClient) != 0 {
				t.Error("a typing mistake counted as an attack")
			}
		})
	}
}

func TestComponentSetUpAccountAcceptsNamesOfExactlyTheLimit(t *testing.T) {
	f := newFixture(t)
	token, proof := f.verifiedToken(t)
	input := goodAccount()
	input.Name, input.JobTitle = strings.Repeat("ã", 120), strings.Repeat("ç", 120)
	if _, err := f.service.SetUpAccount(context.Background(), testClient, string(token), string(proof), input); err != nil {
		t.Errorf("error = %v", err)
	}
}

func TestComponentSetUpAccountNeverLetsAPlatformAdminHoldAMembership(t *testing.T) {
	f := newFixture(t)
	token, proof := f.verifiedToken(t)
	f.admins.adminEmails["first.admin@example.com"] = true
	f.accounts.exists = true
	f.rebuild()
	_, err := f.service.SetUpAccount(context.Background(), testClient, string(token), string(proof), goodAccount())
	if !errors.Is(err, directory.ErrPlatformAdminCannotHoldMembership) || len(f.stager.staged) != 0 {
		t.Errorf("error %v, staged %d", err, len(f.stager.staged))
	}
}

func TestComponentSetUpAccountRefusesEmailsThatAlreadyHaveALogin(t *testing.T) {
	f := newFixture(t)
	token, proof := f.verifiedToken(t)
	f.accounts.exists = true
	_, err := f.service.SetUpAccount(context.Background(), testClient, string(token), string(proof), goodAccount())
	if !errors.Is(err, directory.ErrAccountExists) || len(f.stager.staged) != 0 {
		t.Errorf("error %v, staged %d", err, len(f.stager.staged))
	}
}

func TestComponentSetUpAccountReportsInfrastructureFailures(t *testing.T) {
	failures := map[string]func(*fixture){
		"admin lookup": func(f *fixture) { f.admins.emailErr = errInfrastructure },
		"accounts":     func(f *fixture) { f.accounts.err = errInfrastructure },
		"hasher":       func(f *fixture) { f.hasher.err = errInfrastructure },
		"sealer":       func(f *fixture) { f.secrets.sealErr = errInfrastructure },
		"stager":       func(f *fixture) { f.stager.err = errInfrastructure },
		"limiter":      func(f *fixture) { f.limiter.recentErr = errInfrastructure },
	}
	for name, arrange := range failures {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			token, proof := f.verifiedToken(t)
			arrange(f)
			f.rebuild()
			_, err := f.service.SetUpAccount(context.Background(), testClient, string(token), string(proof), goodAccount())
			if !errors.Is(err, errInfrastructure) {
				t.Errorf("error = %v", err)
			}
		})
	}
}

func TestComponentSetUpAccountReportsRandomnessFailure(t *testing.T) {
	f := newFixture(t)
	token, proof := f.verifiedToken(t)
	f.service = directory.NewService(f.dependenciesWith(&failAfter{remaining: 0}))
	_, err := f.service.SetUpAccount(context.Background(), testClient, string(token), string(proof), goodAccount())
	if !errors.Is(err, errInfrastructure) {
		t.Errorf("error = %v", err)
	}
}

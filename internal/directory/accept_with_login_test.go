package directory_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/totp"
)

type fakeLogins struct {
	login directory.ExistingLogin
	err   error
}

func (f *fakeLogins) FindLogin(context.Context, identity.Email) (directory.ExistingLogin, error) {
	return f.login, f.err
}

func (f *fixture) existingLogin(sealed []byte) {
	f.logins.login = directory.ExistingLogin{UserID: "existing-user", PasswordHash: "hash:" + goodPassword, SealedSecret: sealed}
}

func loginAcceptance(code string) directory.LoginAcceptanceInput {
	return directory.LoginAcceptanceInput{Name: " Ana S. ", JobTitle: "Diretora", Password: goodPassword, Code: code}
}

func TestComponentAPersonAcceptsWithTheirLoginAndAuthenticator(t *testing.T) {
	f := newFixture(t)
	token, proof := f.verifiedToken(t)
	f.existingLogin(authenticatorSecret())

	err := f.service.AcceptWithLogin(context.Background(), testClient, string(token), string(proof), loginAcceptance(f.authenticatorCode()))

	if err != nil || len(f.acceptor.accepted) != 1 {
		t.Fatalf("error %v", err)
	}
	acceptance := f.acceptor.accepted[0]
	if !acceptance.User.Existing || acceptance.User.ID != "existing-user" || acceptance.User.PasswordHash != "" ||
		acceptance.User.LastSecondFactorStep != totp.StepAt(f.clock.Now()) || acceptance.Membership.Name != "Ana S." ||
		acceptance.Membership.JobTitle != "Diretora" || acceptance.Record.Actor != "existing-user" {
		t.Fatalf("acceptance %+v", acceptance)
	}
}

func TestComponentAnEmailCodeUserAcceptsWithTheirPasswordAlone(t *testing.T) {
	f := newFixture(t)
	token, proof := f.verifiedToken(t)
	f.existingLogin(nil)

	if err := f.service.AcceptWithLogin(context.Background(), testClient, string(token), string(proof), loginAcceptance("")); err != nil ||
		f.acceptor.accepted[0].User.LastSecondFactorStep != 0 {
		t.Fatalf("error %v", err)
	}
}

func TestComponentAcceptingWithALoginIsRefused(t *testing.T) {
	cases := map[string]struct {
		setUp func(f *fixture)
		input directory.LoginAcceptanceInput
		want  error
	}{
		"no login":       {setUp: func(f *fixture) { f.logins.err = identity.ErrNotFound }, input: loginAcceptance(""), want: directory.ErrExistingLoginRefused},
		"wrong password": {setUp: func(f *fixture) { f.existingLogin(nil) }, input: directory.LoginAcceptanceInput{Name: "Ana", Password: "other password"}, want: directory.ErrExistingLoginRefused},
		"wrong code":     {setUp: func(f *fixture) { f.existingLogin(authenticatorSecret()) }, input: loginAcceptance("000000"), want: directory.ErrExistingLoginRefused},
		"empty name":     {setUp: func(f *fixture) { f.existingLogin(nil) }, input: directory.LoginAcceptanceInput{Password: goodPassword}, want: directory.ErrInvalidName},
		"lookup failure": {setUp: func(f *fixture) { f.logins.err = errInfrastructure }, input: loginAcceptance(""), want: errInfrastructure},
		"sealed failure": {setUp: func(f *fixture) { f.existingLogin(authenticatorSecret()); f.secrets.openErr = errInfrastructure }, input: loginAcceptance("1"), want: errInfrastructure},
		"store refusal":  {setUp: func(f *fixture) { f.existingLogin(nil); f.acceptor.err = directory.ErrAlreadyMember }, input: loginAcceptance(""), want: directory.ErrAlreadyMember},
	}
	for name, c := range cases {
		f := newFixture(t)
		token, proof := f.verifiedToken(t)
		c.setUp(f)
		err := f.service.AcceptWithLogin(context.Background(), testClient, string(token), string(proof), c.input)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
}

func TestComponentTheInvitedPersonLearnsWhetherTheyHaveALogin(t *testing.T) {
	f := newFixture(t)
	token, _ := f.verifiedToken(t)
	f.accounts.exists = true

	if has, err := f.service.InvitedEmailHasLogin(context.Background(), testClient, string(token)); err != nil || !has {
		t.Fatalf("has %v, error %v", has, err)
	}
	f.accounts.err = errInfrastructure
	if _, err := f.service.InvitedEmailHasLogin(context.Background(), testClient, string(token)); !errors.Is(err, errInfrastructure) {
		t.Fatalf("error %v", err)
	}
}

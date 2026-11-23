package directory_test

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

var sixDigits = regexp.MustCompile(`^[0-9]{6}$`)

func (f *fixture) liveToken(t *testing.T) identity.Token {
	t.Helper()
	token := validToken(t)
	f.addInvitation(token, liveInvitation())
	return token
}

func (f *fixture) lastCode(t *testing.T) string {
	t.Helper()
	if len(f.mailer.codes) == 0 {
		t.Fatal("no code was emailed")
	}
	return f.mailer.codes[len(f.mailer.codes)-1].Code
}

func TestComponentEmailCodeIsSentToTheInvitedEmailAndConfirmedForAProof(t *testing.T) {
	f := newFixture(t)
	token := f.liveToken(t)

	if err := f.service.SendEmailCode(context.Background(), testClient, string(token)); err != nil {
		t.Fatalf("send: %v", err)
	}

	message := f.mailer.codes[0]
	if message.To != "first.admin@example.com" || !sixDigits.MatchString(message.Code) || message.ValidFor != 10*time.Minute {
		t.Errorf("message = %+v", message)
	}
	proof, err := f.service.ConfirmEmailCode(context.Background(), testClient, string(token), message.Code)
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	parsed, err := identity.ParseToken(string(proof))
	if err != nil || f.codes.proofs["invitation-1"] != parsed.Hash() {
		t.Errorf("proof %q does not match the stored hash (%v)", proof, err)
	}
}

func TestComponentEmailCodeWorksOnlyOnce(t *testing.T) {
	f := newFixture(t)
	token := f.liveToken(t)
	_ = f.service.SendEmailCode(context.Background(), testClient, string(token))
	code := f.lastCode(t)
	if _, err := f.service.ConfirmEmailCode(context.Background(), testClient, string(token), code); err != nil {
		t.Fatalf("first confirm: %v", err)
	}
	_, err := f.service.ConfirmEmailCode(context.Background(), testClient, string(token), code)
	if !errors.Is(err, directory.ErrEmailCodeNotActive) {
		t.Errorf("second confirm: error = %v", err)
	}
}

func TestComponentEmailCodeAcceptsSurroundingSpaces(t *testing.T) {
	f := newFixture(t)
	token := f.liveToken(t)
	_ = f.service.SendEmailCode(context.Background(), testClient, string(token))
	if _, err := f.service.ConfirmEmailCode(context.Background(), testClient, string(token), " "+f.lastCode(t)+"\n"); err != nil {
		t.Errorf("error = %v", err)
	}
}

func TestComponentEmailCodeExpiresAfterTenMinutes(t *testing.T) {
	f := newFixture(t)
	token := f.liveToken(t)
	_ = f.service.SendEmailCode(context.Background(), testClient, string(token))
	code := f.lastCode(t)
	f.clock.advance(10 * time.Minute)
	_, err := f.service.ConfirmEmailCode(context.Background(), testClient, string(token), code)
	if !errors.Is(err, directory.ErrEmailCodeNotActive) {
		t.Errorf("error = %v", err)
	}
}

func TestComponentEmailCodeWrongGuessesCountAndFiveEndTheCode(t *testing.T) {
	f := newFixture(t)
	token := f.liveToken(t)
	_ = f.service.SendEmailCode(context.Background(), testClient, string(token))
	right := f.lastCode(t)
	wrong := "000000"
	if right == wrong {
		wrong = "111111"
	}
	for i := range 5 {
		_, err := f.service.ConfirmEmailCode(context.Background(), testClient, string(token), wrong)
		if !errors.Is(err, directory.ErrEmailCodeInvalid) {
			t.Fatalf("guess %d: error = %v", i, err)
		}
	}
	if got := f.limiter.count(directory.ScopeInvitationFailure, testClient); got != 5 {
		t.Errorf("failures counted = %d", got)
	}
	_, err := f.service.ConfirmEmailCode(context.Background(), testClient, string(token), right)
	if !errors.Is(err, directory.ErrEmailCodeNotActive) {
		t.Errorf("the right code after five misses: error = %v", err)
	}
}

func TestComponentEmailCodeSendsAreLimitedPerInvitation(t *testing.T) {
	f := newFixture(t)
	token := f.liveToken(t)
	other := validToken(t)
	otherInvitation := liveInvitation()
	otherInvitation.ID = "invitation-2"
	f.addInvitation(other, otherInvitation)
	for range 3 {
		if err := f.service.SendEmailCode(context.Background(), testClient, string(token)); err != nil {
			t.Fatalf("send: %v", err)
		}
		f.clock.advance(time.Minute)
	}

	err := f.service.SendEmailCode(context.Background(), testClient, string(token))

	var limited *directory.TooManyAttemptsError
	if !errors.As(err, &limited) || limited.RetryAfter != 12*time.Minute || len(f.mailer.codes) != 3 {
		t.Fatalf("error %v, mails %d", err, len(f.mailer.codes))
	}
	if err := f.service.SendEmailCode(context.Background(), testClient, string(other)); err != nil {
		t.Errorf("another invitation: %v", err)
	}
	f.clock.advance(12 * time.Minute)
	if err := f.service.SendEmailCode(context.Background(), testClient, string(token)); err != nil {
		t.Errorf("after the window: %v", err)
	}
}

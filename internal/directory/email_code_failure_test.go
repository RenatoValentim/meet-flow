package directory_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
)

func TestComponentANewEmailCodeReplacesTheOldOneAndRestoresTries(t *testing.T) {
	f := newFixture(t)
	token := f.liveToken(t)
	_ = f.service.SendEmailCode(context.Background(), testClient, string(token))
	first := f.lastCode(t)
	for range 5 {
		_, _ = f.service.ConfirmEmailCode(context.Background(), testClient, string(token), "not-it")
	}
	if err := f.service.SendEmailCode(context.Background(), testClient, string(token)); err != nil {
		t.Fatalf("resend: %v", err)
	}
	second := f.lastCode(t)
	if first != second {
		if _, err := f.service.ConfirmEmailCode(context.Background(), testClient, string(token), first); !errors.Is(err, directory.ErrEmailCodeInvalid) {
			t.Errorf("the replaced code: error = %v", err)
		}
	}
	if _, err := f.service.ConfirmEmailCode(context.Background(), testClient, string(token), second); err != nil {
		t.Errorf("the new code: error = %v", err)
	}
}

func TestComponentEmailCodeStepsRefuseUnusableLinks(t *testing.T) {
	f := newFixture(t)
	unknown := string(validToken(t))
	if err := f.service.SendEmailCode(context.Background(), testClient, unknown); !errors.Is(err, directory.ErrInvitationUnavailable) {
		t.Errorf("send: %v", err)
	}
	if _, err := f.service.ConfirmEmailCode(context.Background(), testClient, unknown, "123456"); !errors.Is(err, directory.ErrInvitationUnavailable) {
		t.Errorf("confirm: %v", err)
	}
}

func TestComponentEmailCodeReportsInfrastructureFailures(t *testing.T) {
	sendFailures := map[string]func(*fixture){
		"limiter":     func(f *fixture) { f.limiter.recentErr = errInfrastructure },
		"store":       func(f *fixture) { f.codes.storeErr = errInfrastructure },
		"mail":        func(f *fixture) { f.mailer.err = errInfrastructure },
		"record send": func(f *fixture) { f.limiter.recordErr = errInfrastructure },
	}
	for name, arrange := range sendFailures {
		t.Run("send "+name, func(t *testing.T) {
			f := newFixture(t)
			token := f.liveToken(t)
			arrange(f)
			if err := f.service.SendEmailCode(context.Background(), testClient, string(token)); !errors.Is(err, errInfrastructure) {
				t.Errorf("error = %v", err)
			}
		})
	}
	confirmFailures := map[string]func(*fixture){
		"claim":   func(f *fixture) { f.codes.claimErr = errInfrastructure },
		"confirm": func(f *fixture) { f.codes.confirmErr = errInfrastructure },
		"record":  func(f *fixture) { f.limiter.recordErr = errInfrastructure },
	}
	for name, arrange := range confirmFailures {
		t.Run("confirm "+name, func(t *testing.T) {
			f := newFixture(t)
			token := f.liveToken(t)
			_ = f.service.SendEmailCode(context.Background(), testClient, string(token))
			code := f.lastCode(t)
			if name == "record" {
				code = "bad-code"
			}
			f.limiter.recordErr = nil
			arrange(f)
			if _, err := f.service.ConfirmEmailCode(context.Background(), testClient, string(token), code); !errors.Is(err, errInfrastructure) {
				t.Errorf("error = %v", err)
			}
		})
	}
}

func TestComponentEmailCodeConfirmationLostToARaceIsRefused(t *testing.T) {
	f := newFixture(t)
	token := f.liveToken(t)
	_ = f.service.SendEmailCode(context.Background(), testClient, string(token))
	f.codes.refuseProof = true
	_, err := f.service.ConfirmEmailCode(context.Background(), testClient, string(token), f.lastCode(t))
	if !errors.Is(err, directory.ErrEmailCodeNotActive) {
		t.Errorf("error = %v", err)
	}
}

func TestComponentEmailCodeReportsRandomnessFailures(t *testing.T) {
	for _, bytes := range []int{0} {
		f := newFixture(t)
		token := f.liveToken(t)
		f.service = directory.NewService(directory.Dependencies{
			Clock: f.clock, Randomness: &failAfter{remaining: bytes}, BaseURL: testBaseURL, Admins: f.admins,
			Mailer: f.mailer, Issuer: f.issuer, Finder: f.finder, Limiter: f.limiter, Codes: f.codes,
		})
		err := f.service.SendEmailCode(context.Background(), testClient, string(token))
		if !errors.Is(err, errInfrastructure) || len(f.mailer.codes) != 0 {
			t.Errorf("after %d bytes: error %v, mails %d", bytes, err, len(f.mailer.codes))
		}
	}
}

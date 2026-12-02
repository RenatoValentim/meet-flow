package smtpmail_test

import (
	"context"
	"errors"
	"net/smtp"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/smtpmail"
)

type sentMail struct {
	address string
	auth    smtp.Auth
	from    string
	to      []string
	message string
}

type recordingSender struct {
	mails []sentMail
	err   error
}

func (r *recordingSender) send(address string, auth smtp.Auth, from string, to []string, message []byte) error {
	if r.err != nil {
		return r.err
	}
	r.mails = append(r.mails, sentMail{address, auth, from, to, string(message)})
	return nil
}

func newMailer(sender *recordingSender, username string) *smtpmail.Mailer {
	return smtpmail.New(smtpmail.Config{
		Address: "mail.example:587", From: "noreply@meet.example", Username: username, Password: "secret",
	}, sender.send)
}

func TestComponentInvitationEmailCarriesTheLinkAndTheExpiry(t *testing.T) {
	sender := &recordingSender{}
	err := newMailer(sender, "").SendInvitation(context.Background(), directory.InvitationMessage{
		To: "first.admin@example.com", Link: "https://meet.example/invitations/abc",
		ExpiresAt: time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC),
	})

	if err != nil || len(sender.mails) != 1 {
		t.Fatalf("error %v, mails %d", err, len(sender.mails))
	}
	mail := sender.mails[0]
	if mail.address != "mail.example:587" || mail.from != "noreply@meet.example" ||
		len(mail.to) != 1 || mail.to[0] != "first.admin@example.com" || mail.auth != nil {
		t.Errorf("mail = %+v", mail)
	}
	for _, want := range []string{
		"From: noreply@meet.example\r\n", "To: first.admin@example.com\r\n", "Subject: ",
		"MIME-Version: 1.0\r\n", "Content-Type: text/plain; charset=UTF-8\r\n",
		"https://meet.example/invitations/abc", "29 November 2026",
	} {
		if !strings.Contains(mail.message, want) {
			t.Errorf("message lacks %q:\n%s", want, mail.message)
		}
	}
}

func TestComponentEmailCodeEmailCarriesTheCodeAndItsLifetime(t *testing.T) {
	sender := &recordingSender{}
	err := newMailer(sender, "").SendEmailCode(context.Background(), directory.EmailCodeMessage{
		To: "first.admin@example.com", Code: "042917", ValidFor: 10 * time.Minute,
	})
	if err != nil || len(sender.mails) != 1 {
		t.Fatalf("error %v, mails %d", err, len(sender.mails))
	}
	message := sender.mails[0].message
	for _, want := range []string{"To: first.admin@example.com\r\n", "042917", "10 minutes"} {
		if !strings.Contains(message, want) {
			t.Errorf("message lacks %q:\n%s", want, message)
		}
	}
}

func TestComponentMailerAuthenticatesWhenGivenCredentials(t *testing.T) {
	sender := &recordingSender{}
	err := newMailer(sender, "mailer").SendEmailCode(context.Background(), directory.EmailCodeMessage{
		To: "a@example.com", Code: "123456", ValidFor: time.Minute,
	})
	if err != nil || sender.mails[0].auth == nil {
		t.Errorf("error %v, auth %v", err, sender.mails[0].auth)
	}
}

func TestComponentMailerReportsDeliveryFailures(t *testing.T) {
	failure := errors.New("connection refused")
	sender := &recordingSender{err: failure}
	mailer := newMailer(sender, "")
	if err := mailer.SendInvitation(context.Background(), directory.InvitationMessage{To: "a@example.com"}); !errors.Is(err, failure) {
		t.Errorf("invitation: error = %v", err)
	}
	if err := mailer.SendEmailCode(context.Background(), directory.EmailCodeMessage{To: "a@example.com"}); !errors.Is(err, failure) {
		t.Errorf("code: error = %v", err)
	}
}

func TestComponentLoginCodeEmailCarriesTheCodeAndItsLifetime(t *testing.T) {
	sender := &recordingSender{}
	err := newMailer(sender, "").SendLoginCode(context.Background(), identity.LoginCodeMessage{
		To: "pessoa@example.com", Code: "730125", ValidFor: 10 * time.Minute,
	})
	if err != nil || len(sender.mails) != 1 {
		t.Fatalf("error %v, mails %d", err, len(sender.mails))
	}
	message := sender.mails[0].message
	for _, want := range []string{"To: pessoa@example.com\r\n", "730125", "10 minutes", "login code"} {
		if !strings.Contains(message, want) {
			t.Errorf("message lacks %q:\n%s", want, message)
		}
	}
}

func TestComponentAccountEmailsCarryTheirMessage(t *testing.T) {
	cases := map[string]func(m *smtpmail.Mailer) error{
		"assignment notice": func(m *smtpmail.Mailer) error {
			return m.SendAssignmentNotice(context.Background(), directory.AssignmentNoticeMessage{To: "a@example.com", Department: "Saúde"})
		},
		"recovery link": func(m *smtpmail.Mailer) error {
			return m.SendRecoveryLink(context.Background(), identity.RecoveryMessage{
				To: "a@example.com", Link: "https://meet.example/password-recovery/abc", ValidFor: 30 * time.Minute,
			})
		},
		"password changed": func(m *smtpmail.Mailer) error {
			return m.SendPasswordChanged(context.Background(), identity.PasswordChangedMessage{To: "a@example.com"})
		},
	}
	wants := map[string][]string{
		"assignment notice": {"Saúde", "Organization Admin"},
		"recovery link":     {"https://meet.example/password-recovery/abc", "30 minutes"},
		"password changed":  {"password was changed", "every open session"},
	}
	for name, send := range cases {
		sender := &recordingSender{}
		if err := send(newMailer(sender, "")); err != nil || len(sender.mails) != 1 {
			t.Fatalf("%s: error %v", name, err)
		}
		for _, want := range append(wants[name], "To: a@example.com\r\n") {
			if !strings.Contains(sender.mails[0].message, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
}

func TestComponentGovernanceEmailsCarryTheirMessage(t *testing.T) {
	effective := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		send  func(m *smtpmail.Mailer) error
		wants []string
	}{
		"vacancy": {func(m *smtpmail.Mailer) error {
			return m.SendVacancyNotice(context.Background(), directory.VacancyMessage{To: "a@example.com", Organization: "Prefeitura"})
		}, []string{"Prefeitura has no Organization Admin"}},
		"appointment": {func(m *smtpmail.Mailer) error {
			return m.SendAppointmentConfirmation(context.Background(), directory.AppointmentMessage{
				To: "a@example.com", Organization: "Prefeitura", Appointee: "nova@example.com", Link: "https://meet.example/admin-appointments/x",
			})
		}, []string{"nova@example.com", "https://meet.example/admin-appointments/x"}},
		"contact": {func(m *smtpmail.Mailer) error {
			return m.SendContactChange(context.Background(), directory.ContactChangeMessage{
				To: "a@example.com", Organization: "Prefeitura", NewContact: "novo@example.com", EffectiveAt: effective,
			})
		}, []string{"novo@example.com", "5 December 2026 12:00 UTC"}},
		"hold": {func(m *smtpmail.Mailer) error {
			return m.SendHoldNotice(context.Background(), identity.HoldNoticeMessage{
				To: "a@example.com", Organization: "Prefeitura", CancelLink: "https://meet.example/admin-recovery-holds/x",
			})
		}, []string{"Prefeitura", "https://meet.example/admin-recovery-holds/x"}},
	}
	for name, c := range cases {
		sender := &recordingSender{}
		if err := c.send(newMailer(sender, "")); err != nil || len(sender.mails) != 1 {
			t.Fatalf("%s: %v", name, err)
		}
		for _, want := range c.wants {
			if !strings.Contains(sender.mails[0].message, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
}

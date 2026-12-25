package smtpmail_test

import (
	"context"
	"errors"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"net/smtp"
	"strings"
	"testing"
	"time"
	"unicode"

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

type readMail struct {
	subject string
	body    string
}

func read(t *testing.T, raw string) readMail {
	t.Helper()
	parsed, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("not a mail: %v\n%s", err, raw)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil {
		t.Fatalf("subject: %v", err)
	}
	if encoding := parsed.Header.Get("Content-Transfer-Encoding"); encoding != "quoted-printable" {
		t.Fatalf("body encoding = %q", encoding)
	}
	body, err := io.ReadAll(quotedprintable.NewReader(parsed.Body))
	if err != nil {
		t.Fatalf("body: %v", err)
	}
	return readMail{subject: subject, body: string(body)}
}

func assertASCII(t *testing.T, raw string) {
	t.Helper()
	for _, char := range raw {
		if char > unicode.MaxASCII {
			t.Fatalf("%q travels unencoded in:\n%s", char, raw)
		}
	}
}

func assertMail(t *testing.T, raw, subject string, wants ...string) {
	t.Helper()
	assertASCII(t, raw)
	got := read(t, raw)
	if got.subject != subject {
		t.Errorf("subject = %q, want %q", got.subject, subject)
	}
	for _, want := range wants {
		if !strings.Contains(got.body, want) {
			t.Errorf("body lacks %q:\n%s", want, got.body)
		}
	}
}

func TestComponentInvitationEmailCarriesTheLinkAndTheExpiry(t *testing.T) {
	sender := &recordingSender{}
	err := newMailer(sender, "").SendInvitation(context.Background(), directory.InvitationMessage{
		To: "first.admin@example.com", Link: "https://meet.example/invitations/abc",
		ExpiresAt: time.Date(2026, 11, 30, 2, 59, 0, 0, time.UTC),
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
	} {
		if !strings.Contains(mail.message, want) {
			t.Errorf("message lacks %q:\n%s", want, mail.message)
		}
	}
	assertMail(t, mail.message, "Convite para o Meet Flow", "https://meet.example/invitations/abc\r\n", "29 de novembro de 2026")
}

func TestComponentEmailCodeEmailCarriesTheCodeAndItsLifetime(t *testing.T) {
	sender := &recordingSender{}
	err := newMailer(sender, "").SendEmailCode(context.Background(), directory.EmailCodeMessage{
		To: "first.admin@example.com", Code: "042917", ValidFor: 10 * time.Minute,
	})
	if err != nil || len(sender.mails) != 1 {
		t.Fatalf("error %v, mails %d", err, len(sender.mails))
	}
	assertMail(t, sender.mails[0].message, "Seu código de verificação do Meet Flow", "código de verificação do Meet Flow é 042917.", "10 minutos")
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
	assertMail(t, sender.mails[0].message, "Seu código de acesso ao Meet Flow", "código de acesso ao Meet Flow é 730125.", "10 minutos", "troque a sua senha")
}

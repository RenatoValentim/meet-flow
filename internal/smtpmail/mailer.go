// Package smtpmail delivers the application's emails through an SMTP server.
package smtpmail

import (
	"context"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

// Config says where and as whom emails are sent. Username and Password are optional.
type Config struct {
	Address  string
	From     string
	Username string
	Password string
}

// SendFunc sends one raw message, as net/smtp.SendMail does.
type SendFunc func(address string, auth smtp.Auth, from string, to []string, message []byte) error

// Mailer sends emails through SMTP.
type Mailer struct {
	config Config
	send   SendFunc
}

// New returns a Mailer that sends with send.
func New(config Config, send SendFunc) *Mailer {
	return &Mailer{config: config, send: send}
}

// SendInvitation emails the Invitation link.
func (m *Mailer) SendInvitation(_ context.Context, message directory.InvitationMessage) error {
	body := fmt.Sprintf("You were invited to join meet-flow.\r\n\r\nOpen this link to accept the Invitation:\r\n%s\r\n\r\n"+
		"The link works once and expires on %s.\r\n", message.Link, message.ExpiresAt.UTC().Format("2 January 2006"))
	return m.deliver(message.To, "You were invited to meet-flow", body)
}

// SendEmailCode emails a verification code.
func (m *Mailer) SendEmailCode(_ context.Context, message directory.EmailCodeMessage) error {
	body := fmt.Sprintf("Your meet-flow verification code is %s.\r\n\r\nIt works once and is valid for %d minutes.\r\n",
		message.Code, int(message.ValidFor/time.Minute))
	return m.deliver(message.To, "Your meet-flow verification code", body)
}

// SendLoginCode emails a login code to its User.
func (m *Mailer) SendLoginCode(_ context.Context, message identity.LoginCodeMessage) error {
	body := fmt.Sprintf("Your meet-flow login code is %s.\r\n\r\nIt works once and is valid for %d minutes. "+
		"If you did not try to log in, change your password.\r\n", message.Code, int(message.ValidFor/time.Minute))
	return m.deliver(message.To, "Your meet-flow login code", body)
}

// SendAssignmentNotice tells a Department Manager that an Organization Admin placed themselves in
// their Department.
func (m *Mailer) SendAssignmentNotice(_ context.Context, message directory.AssignmentNoticeMessage) error {
	body := fmt.Sprintf("An Organization Admin placed themselves in your Department %s and can now see its work.\r\n\r\n"+
		"If you did not expect this, talk to your Organization Admins.\r\n", message.Department)
	return m.deliver(message.To, "An Organization Admin joined your Department", body)
}

// SendRecoveryLink emails a password recovery link.
func (m *Mailer) SendRecoveryLink(_ context.Context, message identity.RecoveryMessage) error {
	body := fmt.Sprintf("Someone asked to reset your meet-flow password. To choose a new one, open:\r\n\r\n%s\r\n\r\n"+
		"The link works once, for %d minutes. If it was not you, ignore this email.\r\n", message.Link, int(message.ValidFor/time.Minute))
	return m.deliver(message.To, "Reset your meet-flow password", body)
}

// SendPasswordChanged tells a User their password changed and every session ended.
func (m *Mailer) SendPasswordChanged(_ context.Context, message identity.PasswordChangedMessage) error {
	body := "Your meet-flow password was changed, and every open session was ended.\r\n\r\n" +
		"If it was not you, reset your password now and tell your Organization Admins.\r\n"
	return m.deliver(message.To, "Your meet-flow password was changed", body)
}

// SendHoldNotice tells another Organization Admin or the Organization Contact about an Admin
// Recovery Hold and how to cancel it.
func (m *Mailer) SendHoldNotice(_ context.Context, message identity.HoldNoticeMessage) error {
	body := fmt.Sprintf("An Organization Admin of %s replaced a lost second factor. Their admin powers are withheld "+
		"for 24 hours.\r\n\r\nIf you do not recognize this, cancel it here, which suspends that Membership:\r\n\r\n%s\r\n",
		message.Organization, message.CancelLink)
	return m.deliver(message.To, "An Organization Admin recovered their login", body)
}

// SendVacancyNotice tells the Organization Contact or nicfilms that an Organization has no
// Organization Admin left.
func (m *Mailer) SendVacancyNotice(_ context.Context, message directory.VacancyMessage) error {
	body := fmt.Sprintf("%s has no Organization Admin now. Everyone keeps working, but admin-only actions wait.\r\n\r\n"+
		"The Organization Contact can ask nicfilms to appoint a new Organization Admin.\r\n", message.Organization)
	return m.deliver(message.To, "An Organization has no Organization Admin", body)
}

// SendAppointmentConfirmation asks the Organization Contact to confirm a new Organization Admin.
func (m *Mailer) SendAppointmentConfirmation(_ context.Context, message directory.AppointmentMessage) error {
	body := fmt.Sprintf("nicfilms was asked to make %s an Organization Admin of %s.\r\n\r\n"+
		"Nothing happens until you confirm here:\r\n\r\n%s\r\n\r\nIf you did not ask for this, ignore this email.\r\n",
		message.Appointee, message.Organization, message.Link)
	return m.deliver(message.To, "Confirm a new Organization Admin", body)
}

// SendContactChange tells the current Organization Contact who replaces them and when.
func (m *Mailer) SendContactChange(_ context.Context, message directory.ContactChangeMessage) error {
	body := fmt.Sprintf("%s will become the Organization Contact of %s on %s.\r\n\r\n"+
		"If you did not expect this, contact nicfilms before then.\r\n",
		message.NewContact, message.Organization, message.EffectiveAt.UTC().Format("2 January 2006 15:04 UTC"))
	return m.deliver(message.To, "The Organization Contact is changing", body)
}

// SendPlatformInvitation invites a person to become a Platform Admin.
func (m *Mailer) SendPlatformInvitation(_ context.Context, message identity.PlatformInvitationMessage) error {
	body := fmt.Sprintf("You were invited to become a meet-flow Platform Admin. To accept, open:\r\n\r\n%s\r\n\r\n"+
		"The link works until %s. You will need an authenticator app.\r\n", message.Link, message.ExpiresAt.UTC().Format("2 January 2006"))
	return m.deliver(message.To, "You are invited to be a meet-flow Platform Admin", body)
}

// SendSecondFactorAlert warns a User that their second factor was refused many times.
func (m *Mailer) SendSecondFactorAlert(_ context.Context, message identity.SecondFactorAlertMessage) error {
	body := "Someone entered your meet-flow password correctly but failed your second factor many times.\r\n\r\n" +
		"If it was not you, your password is known to someone else: reset it now from the login page.\r\n"
	return m.deliver(message.To, "Repeated failed logins on your meet-flow account", body)
}

func (m *Mailer) deliver(to identity.Email, subject, body string) error {
	headers := []string{
		"From: " + m.config.From, "To: " + string(to), "Subject: " + subject,
		"MIME-Version: 1.0", "Content-Type: text/plain; charset=UTF-8",
	}
	message := []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + body)
	if err := m.send(m.config.Address, m.auth(), m.config.From, []string{string(to)}, message); err != nil {
		return fmt.Errorf("send email: %w", err)
	}
	return nil
}

func (m *Mailer) auth() smtp.Auth {
	if m.config.Username == "" {
		return nil
	}
	host, _, _ := net.SplitHostPort(m.config.Address)
	return smtp.PlainAuth("", m.config.Username, m.config.Password, host)
}

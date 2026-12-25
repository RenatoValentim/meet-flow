// Package smtpmail delivers the application's emails, in Portuguese, through an SMTP server.
package smtpmail

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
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
	body := fmt.Sprintf("Você recebeu um convite para entrar no Meet Flow.\r\n\r\nAbra este link para aceitar:\r\n\r\n%s\r\n\r\n"+
		"O link funciona uma única vez e vale até %s.\r\n", message.Link, date(message.ExpiresAt))
	return m.deliver(message.To, "Convite para o Meet Flow", body)
}

// SendEmailCode emails a verification code.
func (m *Mailer) SendEmailCode(_ context.Context, message directory.EmailCodeMessage) error {
	body := fmt.Sprintf("Seu código de verificação do Meet Flow é %s.\r\n\r\nEle funciona uma única vez e vale por %d minutos.\r\n",
		message.Code, int(message.ValidFor/time.Minute))
	return m.deliver(message.To, "Seu código de verificação do Meet Flow", body)
}

// SendLoginCode emails a login code to its User.
func (m *Mailer) SendLoginCode(_ context.Context, message identity.LoginCodeMessage) error {
	body := fmt.Sprintf("Seu código de acesso ao Meet Flow é %s.\r\n\r\nEle funciona uma única vez e vale por %d minutos. "+
		"Se você não tentou entrar, troque a sua senha.\r\n", message.Code, int(message.ValidFor/time.Minute))
	return m.deliver(message.To, "Seu código de acesso ao Meet Flow", body)
}

// SendAssignmentNotice tells a Department Manager that an Organization Admin placed themselves in
// their Department.
func (m *Mailer) SendAssignmentNotice(_ context.Context, message directory.AssignmentNoticeMessage) error {
	body := fmt.Sprintf("Uma pessoa que administra a organização entrou no seu departamento %s e agora pode ver o trabalho dele.\r\n\r\n"+
		"Se você não esperava por isso, fale com quem administra a organização.\r\n", message.Department)
	return m.deliver(message.To, "Um administrador entrou no seu departamento", body)
}

// SendRecoveryLink emails a password recovery link.
func (m *Mailer) SendRecoveryLink(_ context.Context, message identity.RecoveryMessage) error {
	body := fmt.Sprintf("Recebemos um pedido para trocar a sua senha do Meet Flow. Para criar uma nova, abra:\r\n\r\n%s\r\n\r\n"+
		"O link funciona uma única vez e vale por %d minutos. Se não foi você, ignore este e-mail.\r\n",
		message.Link, int(message.ValidFor/time.Minute))
	return m.deliver(message.To, "Crie uma nova senha do Meet Flow", body)
}

// SendPasswordChanged tells a User their password changed and every session ended.
func (m *Mailer) SendPasswordChanged(_ context.Context, message identity.PasswordChangedMessage) error {
	body := "A sua senha do Meet Flow foi trocada, e todas as sessões abertas foram encerradas.\r\n\r\n" +
		"Se não foi você, crie uma nova senha agora e avise quem administra a sua organização.\r\n"
	return m.deliver(message.To, "A sua senha do Meet Flow foi trocada", body)
}

// SendHoldNotice tells another Organization Admin or the Organization Contact about an Admin
// Recovery Hold and how to cancel it.
func (m *Mailer) SendHoldNotice(_ context.Context, message identity.HoldNoticeMessage) error {
	body := fmt.Sprintf("Uma pessoa que administra a organização %s trocou o segundo fator que tinha perdido. "+
		"Os poderes de administração dela ficam suspensos por 24 horas.\r\n\r\n"+
		"Se você não reconhece isso, cancele aqui. O cancelamento suspende o acesso dessa pessoa à organização:\r\n\r\n%s\r\n",
		message.Organization, message.CancelLink)
	return m.deliver(message.To, "Um administrador recuperou o acesso", body)
}

// SendVacancyNotice tells the Organization Contact or nicfilms that an Organization has no
// Organization Admin left.
func (m *Mailer) SendVacancyNotice(_ context.Context, message directory.VacancyMessage) error {
	body := fmt.Sprintf("A organização %s está sem administrador. Todos continuam trabalhando, mas o que depende de um administrador "+
		"fica esperando.\r\n\r\nO contato da organização pode pedir à nicfilms que indique um novo administrador.\r\n", message.Organization)
	return m.deliver(message.To, "Uma organização está sem administrador", body)
}

// SendAppointmentConfirmation asks the Organization Contact to confirm a new Organization Admin.
func (m *Mailer) SendAppointmentConfirmation(_ context.Context, message directory.AppointmentMessage) error {
	body := fmt.Sprintf("A nicfilms recebeu um pedido para que %s passe a administrar a organização %s.\r\n\r\n"+
		"Nada muda até você confirmar aqui:\r\n\r\n%s\r\n\r\nSe você não pediu isso, ignore este e-mail.\r\n",
		message.Appointee, message.Organization, message.Link)
	return m.deliver(message.To, "Confirme um novo administrador da organização", body)
}

// SendContactChange tells the current Organization Contact who replaces them and when.
func (m *Mailer) SendContactChange(_ context.Context, message directory.ContactChangeMessage) error {
	body := fmt.Sprintf("%s vai passar a ser o contato da organização %s em %s, às %s (horário de Brasília).\r\n\r\n"+
		"Se você não esperava por isso, fale com a nicfilms antes dessa data.\r\n",
		message.NewContact, message.Organization, date(message.EffectiveAt), hour(message.EffectiveAt))
	return m.deliver(message.To, "O contato da organização vai mudar", body)
}

// SendPlatformInvitation invites a person to become a Platform Admin.
func (m *Mailer) SendPlatformInvitation(_ context.Context, message identity.PlatformInvitationMessage) error {
	body := fmt.Sprintf("Você recebeu um convite para administrar a plataforma Meet Flow. Para aceitar, abra:\r\n\r\n%s\r\n\r\n"+
		"O link vale até %s. Você vai precisar de um aplicativo autenticador.\r\n", message.Link, date(message.ExpiresAt))
	return m.deliver(message.To, "Convite para administrar a plataforma Meet Flow", body)
}

// SendSecondFactorAlert warns a User that their second factor was refused many times.
func (m *Mailer) SendSecondFactorAlert(_ context.Context, message identity.SecondFactorAlertMessage) error {
	body := "Alguém acertou a sua senha do Meet Flow, mas errou o código de verificação muitas vezes.\r\n\r\n" +
		"Se não foi você, outra pessoa sabe a sua senha: crie uma nova agora, em \"Esqueci minha senha\", na tela de entrada.\r\n"
	return m.deliver(message.To, "Tentativas de acesso à sua conta do Meet Flow", body)
}

func (m *Mailer) deliver(to identity.Email, subject, body string) error {
	headers := []string{
		"From: " + m.config.From, "To: " + string(to), "Subject: " + mime.QEncoding.Encode("utf-8", subject),
		"MIME-Version: 1.0", "Content-Type: text/plain; charset=UTF-8", "Content-Transfer-Encoding: quoted-printable",
	}
	message := bytes.NewBufferString(strings.Join(headers, "\r\n") + "\r\n\r\n")
	encoder := quotedprintable.NewWriter(message)
	_, err := encoder.Write([]byte(body))
	err = errors.Join(err, encoder.Close())
	if err == nil {
		err = m.send(m.config.Address, m.auth(), m.config.From, []string{string(to)}, message.Bytes())
	}
	if err != nil {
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

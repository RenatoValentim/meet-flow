package smtpmail_test

import (
	"context"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/smtpmail"
)

func TestComponentEveryOtherEmailIsInPortugueseAndCarriesItsMessage(t *testing.T) {
	ctx := context.Background()
	cases := map[string]struct {
		send    func(m *smtpmail.Mailer) error
		subject string
		wants   []string
	}{
		"assignment notice": {func(m *smtpmail.Mailer) error {
			return m.SendAssignmentNotice(ctx, directory.AssignmentNoticeMessage{To: "a@example.com", Department: "Saúde"})
		}, "Um administrador entrou no seu departamento", []string{"departamento Saúde", "administra a organização"}},
		"recovery link": {func(m *smtpmail.Mailer) error {
			return m.SendRecoveryLink(ctx, identity.RecoveryMessage{
				To: "a@example.com", Link: "https://meet.example/password-recovery/abc", ValidFor: 30 * time.Minute,
			})
		}, "Crie uma nova senha do Meet Flow", []string{"https://meet.example/password-recovery/abc\r\n", "30 minutos"}},
		"password changed": {func(m *smtpmail.Mailer) error {
			return m.SendPasswordChanged(ctx, identity.PasswordChangedMessage{To: "a@example.com"})
		}, "A sua senha do Meet Flow foi trocada", []string{"todas as sessões abertas foram encerradas"}},
		"hold": {func(m *smtpmail.Mailer) error {
			return m.SendHoldNotice(ctx, identity.HoldNoticeMessage{
				To: "a@example.com", Organization: "Prefeitura", CancelLink: "https://meet.example/admin-recovery-holds/x",
			})
		}, "Um administrador recuperou o acesso", []string{"Prefeitura", "24 horas", "https://meet.example/admin-recovery-holds/x\r\n"}},
		"vacancy": {func(m *smtpmail.Mailer) error {
			return m.SendVacancyNotice(ctx, directory.VacancyMessage{To: "a@example.com", Organization: "Prefeitura"})
		}, "Uma organização está sem administrador", []string{"A organização Prefeitura está sem administrador", "nicfilms"}},
		"appointment": {func(m *smtpmail.Mailer) error {
			return m.SendAppointmentConfirmation(ctx, directory.AppointmentMessage{
				To: "a@example.com", Organization: "Prefeitura", Appointee: "nova@example.com", Link: "https://meet.example/admin-appointments/x",
			})
		}, "Confirme um novo administrador da organização", []string{"nova@example.com", "Prefeitura", "https://meet.example/admin-appointments/x\r\n"}},
		"contact": {func(m *smtpmail.Mailer) error {
			return m.SendContactChange(ctx, directory.ContactChangeMessage{
				To: "a@example.com", Organization: "Prefeitura", NewContact: "novo@example.com",
				EffectiveAt: time.Date(2026, 12, 5, 2, 5, 0, 0, time.UTC),
			})
		}, "O contato da organização vai mudar", []string{"novo@example.com", "Prefeitura", "4 de dezembro de 2026, às 23:05 (horário de Brasília)"}},
		"platform invitation": {func(m *smtpmail.Mailer) error {
			return m.SendPlatformInvitation(ctx, identity.PlatformInvitationMessage{
				To: "a@example.com", Link: "https://meet.example/platform-admin-invitations/x", ExpiresAt: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC),
			})
		}, "Convite para administrar a plataforma Meet Flow", []string{
			"https://meet.example/platform-admin-invitations/x\r\n", "1 de março de 2026", "aplicativo autenticador",
		}},
		"second factor alert": {func(m *smtpmail.Mailer) error {
			return m.SendSecondFactorAlert(ctx, identity.SecondFactorAlertMessage{To: "a@example.com"})
		}, "Tentativas de acesso à sua conta do Meet Flow", []string{"acertou a sua senha", "crie uma nova agora"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			sender := &recordingSender{}
			if err := c.send(newMailer(sender, "")); err != nil || len(sender.mails) != 1 {
				t.Fatalf("error %v, mails %d", err, len(sender.mails))
			}
			assertMail(t, sender.mails[0].message, c.subject, c.wants...)
		})
	}
}

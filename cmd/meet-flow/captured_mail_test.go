package main

import (
	"context"
	"strings"
	"sync"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

type capturedMail struct {
	mu          sync.Mutex
	invitations []directory.InvitationMessage
	codes       []directory.EmailCodeMessage
	loginCodes  []identity.LoginCodeMessage
	notices     []directory.AssignmentNoticeMessage
	recoveries  []identity.RecoveryMessage
	changes     []identity.PasswordChangedMessage
	holds       []identity.HoldNoticeMessage
	vacancies   []directory.VacancyMessage
	appointment []directory.AppointmentMessage
	contacts    []directory.ContactChangeMessage
	platforms   []identity.PlatformInvitationMessage
	alerts      []identity.SecondFactorAlertMessage
}

func (c *capturedMail) SendSecondFactorAlert(_ context.Context, message identity.SecondFactorAlertMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.alerts = append(c.alerts, message)
	return nil
}

func (c *capturedMail) secondFactorAlerts() []identity.SecondFactorAlertMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]identity.SecondFactorAlertMessage(nil), c.alerts...)
}

func (c *capturedMail) SendPlatformInvitation(_ context.Context, message identity.PlatformInvitationMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.platforms = append(c.platforms, message)
	return nil
}

func (c *capturedMail) lastPlatformInvitation() identity.PlatformInvitationMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.platforms[len(c.platforms)-1]
}

func (c *capturedMail) SendVacancyNotice(_ context.Context, message directory.VacancyMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.vacancies = append(c.vacancies, message)
	return nil
}

func (c *capturedMail) SendAppointmentConfirmation(_ context.Context, message directory.AppointmentMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.appointment = append(c.appointment, message)
	return nil
}

func (c *capturedMail) SendContactChange(_ context.Context, message directory.ContactChangeMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.contacts = append(c.contacts, message)
	return nil
}

func (c *capturedMail) vacancyNotices() []directory.VacancyMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]directory.VacancyMessage(nil), c.vacancies...)
}

func (c *capturedMail) lastAppointment() directory.AppointmentMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.appointment[len(c.appointment)-1]
}

func (c *capturedMail) contactChanges() []directory.ContactChangeMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]directory.ContactChangeMessage(nil), c.contacts...)
}

func (c *capturedMail) SendHoldNotice(_ context.Context, message identity.HoldNoticeMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.holds = append(c.holds, message)
	return nil
}

func (c *capturedMail) holdNotices() []identity.HoldNoticeMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]identity.HoldNoticeMessage(nil), c.holds...)
}

func (c *capturedMail) SendRecoveryLink(_ context.Context, message identity.RecoveryMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.recoveries = append(c.recoveries, message)
	return nil
}

func (c *capturedMail) SendPasswordChanged(_ context.Context, message identity.PasswordChangedMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.changes = append(c.changes, message)
	return nil
}

func (c *capturedMail) lastRecovery() identity.RecoveryMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.recoveries[len(c.recoveries)-1]
}

func (c *capturedMail) recoveryCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.recoveries)
}

func (c *capturedMail) passwordChanges() []identity.PasswordChangedMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]identity.PasswordChangedMessage(nil), c.changes...)
}

func (c *capturedMail) SendAssignmentNotice(_ context.Context, message directory.AssignmentNoticeMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.notices = append(c.notices, message)
	return nil
}

func (c *capturedMail) assignmentNotices() []directory.AssignmentNoticeMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]directory.AssignmentNoticeMessage(nil), c.notices...)
}

func (c *capturedMail) SendLoginCode(_ context.Context, message identity.LoginCodeMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loginCodes = append(c.loginCodes, message)
	return nil
}

func (c *capturedMail) lastLoginCode() identity.LoginCodeMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loginCodes[len(c.loginCodes)-1]
}

func (c *capturedMail) SendInvitation(_ context.Context, message directory.InvitationMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.invitations = append(c.invitations, message)
	return nil
}

func (c *capturedMail) SendEmailCode(_ context.Context, message directory.EmailCodeMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.codes = append(c.codes, message)
	return nil
}

func (c *capturedMail) lastInvitation() directory.InvitationMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.invitations[len(c.invitations)-1]
}

func (c *capturedMail) lastCode() directory.EmailCodeMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.codes[len(c.codes)-1]
}

func (c *capturedMail) invitationCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.invitations)
}

func (c *capturedMail) codeCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.codes)
}

func tokenFromLink(link string) string {
	return link[strings.LastIndex(link, "/")+1:]
}

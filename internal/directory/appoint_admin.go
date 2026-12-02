package directory

import (
	"context"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	appointmentLinkPath = "/admin-appointments/"
	contactChangeDelay  = 72 * time.Hour
)

// RequestAppointment records, on behalf of a Platform Admin and at the Organization Contact's request,
// that a person should become Organization Admin of an Active Organization, and emails the
// Organization Contact a link to confirm it. No Invitation is sent before that confirmation (D2). It
// returns organizations.ErrPlatformAdminRequired, ErrInvalidInviteeEmail,
// ErrPlatformAdminCannotHoldMembership, organizations.ErrNotFound, or ErrOrganizationNotActive.
func (s *Service) RequestAppointment(ctx context.Context, actor identity.UserID, id organizations.ID, rawEmail string) error {
	email, err := s.checkInvitee(ctx, actor, rawEmail)
	if err != nil {
		return err
	}
	if !isCanonical(string(id)) {
		return organizations.ErrNotFound
	}
	token, err := identity.GenerateToken(s.Randomness)
	if err != nil {
		return err
	}
	ids, err := s.newIDs(1)
	if err != nil {
		return err
	}
	now := s.Clock.Now()
	appointment := Appointment{Token: token.Hash(), Organization: id, Email: email, RequestedBy: actor,
		ExpiresAt: now.Add(invitationLifetime), Record: audit.Record{ID: ids[0], Actor: actor,
			Action: audit.ActionAdminAppointmentRequested, OrganizationID: string(id), OccurredAt: now}}
	view, err := s.Governance.CreateAppointment(ctx, appointment, now)
	if err != nil {
		return fmt.Errorf("create appointment: %w", err)
	}
	message := AppointmentMessage{To: view.Contact, Organization: view.Organization, Appointee: email,
		Link: s.BaseURL + appointmentLinkPath + string(token)}
	if err := s.Notices.SendAppointmentConfirmation(ctx, message); err != nil {
		return fmt.Errorf("send appointment confirmation: %w", err)
	}
	return nil
}

// ViewAppointment shows the Organization Contact which person an Appointment names, consuming
// nothing. It returns ErrAppointmentUnavailable.
func (s *Service) ViewAppointment(ctx context.Context, rawToken string) (AppointmentView, error) {
	token, err := identity.ParseToken(rawToken)
	if err != nil {
		return AppointmentView{}, ErrAppointmentUnavailable
	}
	view, err := s.Governance.FindAppointment(ctx, token.Hash(), s.Clock.Now())
	if err != nil {
		return AppointmentView{}, appointmentFailure(err)
	}
	return view, nil
}

// ConfirmAppointment lets the Organization Contact confirm an Appointment, which sends the
// Organization Admin Invitation. It works once. It returns ErrAppointmentUnavailable.
func (s *Service) ConfirmAppointment(ctx context.Context, rawToken string) error {
	token, err := identity.ParseToken(rawToken)
	if err != nil {
		return ErrAppointmentUnavailable
	}
	invitationToken, invitation, record, err := s.prepare("", "", "")
	if err != nil {
		return err
	}
	invitation.Appointment = true
	email, err := s.Governance.ConfirmAppointment(ctx, token.Hash(), s.Clock.Now(), invitation, record)
	if err != nil {
		return appointmentFailure(err)
	}
	invitation.Email = email
	_, err = s.deliver(ctx, invitationToken, invitation)
	return err
}

// ChangeContact schedules a new Organization Contact on behalf of a Platform Admin. It takes effect
// after 72 hours, and the current Organization Contact is told at once (D2, PRIV-5). It returns
// organizations.ErrPlatformAdminRequired, ErrInvalidInviteeEmail, or organizations.ErrNotFound.
func (s *Service) ChangeContact(ctx context.Context, actor identity.UserID, id organizations.ID, rawEmail string) error {
	email, err := s.checkInvitee(ctx, actor, rawEmail)
	if err != nil {
		return err
	}
	if !isCanonical(string(id)) {
		return organizations.ErrNotFound
	}
	ids, err := s.newIDs(1)
	if err != nil {
		return err
	}
	now := s.Clock.Now()
	change := ContactChange{Organization: id, Email: email, EffectiveAt: now.Add(contactChangeDelay),
		Record: audit.Record{ID: ids[0], Actor: actor, Action: audit.ActionOrganizationContactChangeRequested,
			OrganizationID: string(id), OccurredAt: now}}
	current, err := s.Governance.ScheduleContactChange(ctx, change, now)
	if err != nil {
		return fmt.Errorf("schedule contact change: %w", err)
	}
	message := ContactChangeMessage{To: current.Contact, Organization: current.Organization, NewContact: email, EffectiveAt: change.EffectiveAt}
	if err := s.Notices.SendContactChange(ctx, message); err != nil {
		return fmt.Errorf("send contact change notice: %w", err)
	}
	return nil
}

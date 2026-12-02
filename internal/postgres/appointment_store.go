package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	selectContactView = `SELECT o.name, effective_contact(o, $2), o.status FROM organizations o WHERE o.id = $1`
	insertAppointment = `INSERT INTO admin_appointments (token_hash, organization_id, email, requested_by, expires_at)
		VALUES ($1, $2, $3, $4, $5)`
	selectAppointment = `SELECT o.name, effective_contact(o, $2), a.email FROM admin_appointments a
		JOIN organizations o ON o.id = a.organization_id
		WHERE a.token_hash = $1 AND a.confirmed_at IS NULL AND a.expires_at > $2`
	confirmAppointment = `UPDATE admin_appointments SET confirmed_at = $2
		WHERE token_hash = $1 AND confirmed_at IS NULL AND expires_at > $2
		RETURNING organization_id::text, email, requested_by::text`
	insertAppointedInvitation = `INSERT INTO invitations
		(id, organization_id, email, role, token_hash, user_id, invited_by, created_at, expires_at, appointment)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, true)`
	applyDueContact = `UPDATE organizations SET contact_email = pending_contact_email, pending_contact_email = NULL,
		contact_change_at = NULL WHERE id = $1 AND contact_change_at <= $2`
	scheduleContact = `UPDATE organizations SET pending_contact_email = $2, contact_change_at = $3 WHERE id = $1`
)

// CreateAppointment stores the Appointment for an Active Organization with its Audit Record and
// returns the Organization's name and current Organization Contact. It returns organizations.ErrNotFound
// or directory.ErrOrganizationNotActive.
func (s *Store) CreateAppointment(ctx context.Context, appointment directory.Appointment, now time.Time) (directory.AppointmentView, error) {
	var view directory.AppointmentView
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		found, status, err := organizationView(ctx, tx, selectContactView, appointment.Organization, now)
		if err != nil {
			return err
		}
		if organizations.Status(status) != organizations.StatusActive {
			return directory.ErrOrganizationNotActive
		}
		view = found
		_, err = tx.Exec(ctx, insertAppointment, appointment.Token[:], string(appointment.Organization),
			string(appointment.Email), string(appointment.RequestedBy), appointment.ExpiresAt)
		if err != nil {
			return err
		}
		return insertRecord(ctx, tx, appointment.Record)
	})
	if err != nil {
		return directory.AppointmentView{}, fmt.Errorf("create appointment: %w", err)
	}
	return view, nil
}

// FindAppointment returns the unconfirmed, unexpired Appointment with hash, or identity.ErrNotFound.
func (s *Store) FindAppointment(ctx context.Context, hash identity.TokenHash, now time.Time) (directory.AppointmentView, error) {
	var view directory.AppointmentView
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectAppointment, hash[:], now).Scan(&view.Organization, (*string)(&view.Contact), (*string)(&view.Email))
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return directory.AppointmentView{}, identity.ErrNotFound
	}
	if err != nil {
		return directory.AppointmentView{}, fmt.Errorf("select appointment: %w", err)
	}
	return view, nil
}

// ConfirmAppointment confirms the Appointment and stores the Organization Admin Invitation it names,
// with its Audit Record, in one transaction. It returns identity.ErrNotFound when the Appointment is
// unusable.
func (s *Store) ConfirmAppointment(
	ctx context.Context, hash identity.TokenHash, now time.Time, invitation directory.NewInvitation, record audit.Record,
) (identity.Email, error) {
	var organization, email, requester string
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, confirmAppointment, hash[:], now).Scan(&organization, &email, &requester); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, insertAppointedInvitation, string(invitation.ID), organization, email, string(directory.RoleOrganizationAdmin),
			invitation.TokenHash[:], string(invitation.UserID), requester, invitation.CreatedAt, invitation.ExpiresAt)
		if err != nil {
			return err
		}
		record.Actor, record.OrganizationID = identity.UserID(requester), organization
		return insertRecord(ctx, tx, record)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", identity.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("confirm appointment: %w", err)
	}
	return identity.Email(email), nil
}

// ScheduleContactChange stores the new Organization Contact to take effect later, with its Audit
// Record, and returns the current Organization Contact. It returns organizations.ErrNotFound.
func (s *Store) ScheduleContactChange(ctx context.Context, change directory.ContactChange, now time.Time) (directory.AppointmentView, error) {
	var view directory.AppointmentView
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, applyDueContact, string(change.Organization), now); err != nil {
			return err
		}
		found, _, err := organizationView(ctx, tx, selectContactView, change.Organization, now)
		if err != nil {
			return err
		}
		view = found
		if _, err := tx.Exec(ctx, scheduleContact, string(change.Organization), string(change.Email), change.EffectiveAt); err != nil {
			return err
		}
		return insertRecord(ctx, tx, change.Record)
	})
	if err != nil {
		return directory.AppointmentView{}, fmt.Errorf("schedule contact change: %w", err)
	}
	return view, nil
}

package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	leaveAdminRole = `UPDATE memberships SET organization_role = NULL
		WHERE user_id = $1 AND status = 'active' AND organization_role = 'organization_admin'`
	grantSuccessor = `UPDATE memberships SET organization_role = 'organization_admin'
		WHERE id = $1 AND status = 'active' AND user_id <> $2`
	anyAdminLeft  = `SELECT EXISTS (SELECT 1 FROM memberships WHERE status = 'active' AND organization_role = 'organization_admin')`
	selectVacancy = `SELECT o.name, array_append(COALESCE(
			(SELECT array_agg(u.email) FROM platform_admins a JOIN users u ON u.id = a.user_id), '{}'), effective_contact(o, $1))
		FROM organizations o`
)

// LeaveAdmin removes the Organization Admin role of the departing User, grants it to the successor if
// any, and stores the Audit Records, within the scope of the Organization. It returns the vacancy to
// announce, which is empty while an Organization Admin remains.
func (s *Store) LeaveAdmin(ctx context.Context, departure directory.Departure) (directory.Vacancy, error) {
	var vacancy directory.Vacancy
	err := s.inScope(ctx, activeOrganizationScope(departure.Organization), func(tx pgx.Tx) error {
		if err := changeRoles(ctx, tx, departure); err != nil {
			return err
		}
		var remains bool
		if err := tx.QueryRow(ctx, anyAdminLeft).Scan(&remains); err != nil || remains {
			return err
		}
		var recipients []string
		if err := tx.QueryRow(ctx, selectVacancy, departure.At).Scan(&vacancy.Organization, &recipients); err != nil {
			return err
		}
		for _, recipient := range recipients {
			vacancy.Recipients = append(vacancy.Recipients, identity.Email(recipient))
		}
		return nil
	})
	if err != nil {
		return directory.Vacancy{}, fmt.Errorf("leave admin: %w", err)
	}
	return vacancy, nil
}

func changeRoles(ctx context.Context, tx pgx.Tx, departure directory.Departure) error {
	tag, err := tx.Exec(ctx, leaveAdminRole, string(departure.User))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return organizations.ErrOrganizationAdminRequired
	}
	if err := insertRecord(ctx, tx, departure.Left); err != nil {
		return err
	}
	if departure.Successor == "" {
		return nil
	}
	tag, err = tx.Exec(ctx, grantSuccessor, string(departure.Successor), string(departure.User))
	if err != nil {
		return auditorFailure(err)
	}
	if tag.RowsAffected() != 1 {
		return directory.ErrMembershipNotFound
	}
	return insertRecord(ctx, tx, departure.Granted)
}

func organizationView(ctx context.Context, tx pgx.Tx, query string, id organizations.ID, now time.Time) (directory.AppointmentView, string, error) {
	var view directory.AppointmentView
	var status string
	err := tx.QueryRow(ctx, query, string(id), now).Scan(&view.Organization, (*string)(&view.Contact), &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return directory.AppointmentView{}, "", organizations.ErrNotFound
	}
	return view, status, err
}

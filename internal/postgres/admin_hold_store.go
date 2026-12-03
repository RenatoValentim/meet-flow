package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	selectAdminAnywhere = `SELECT EXISTS (SELECT 1 FROM memberships
		WHERE user_id = $1 AND status = 'active' AND organization_role = 'organization_admin')`
	selectAdminMemberships = `SELECT m.id::text, o.id::text, o.name,
			array_append(COALESCE(array_agg(u.email) FILTER (WHERE u.email IS NOT NULL), '{}'), effective_contact(o, $2))
		FROM memberships m JOIN organizations o ON o.id = m.organization_id
		LEFT JOIN memberships peer ON peer.organization_id = m.organization_id AND peer.id <> m.id
			AND peer.status = 'active' AND peer.organization_role = 'organization_admin'
		LEFT JOIN users u ON u.id = peer.user_id
		WHERE m.user_id = $1 AND m.status = 'active' AND m.organization_role = 'organization_admin'
		GROUP BY m.id, o.id`
	insertHold = `INSERT INTO admin_recovery_holds (token_hash, membership_id, until) VALUES ($1, $2, $3)`
)

// IsOrganizationAdminAnywhere reports whether user holds an active Organization Admin Membership in
// any Organization.
func (s *Store) IsOrganizationAdminAnywhere(ctx context.Context, user identity.UserID) (bool, error) {
	var admin bool
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectAdminAnywhere, string(user)).Scan(&admin)
	})
	if err != nil {
		return false, fmt.Errorf("check organization admin anywhere: %w", err)
	}
	return admin, nil
}

// AdminMemberships returns every Organization where user holds an active Organization Admin
// Membership, with the emails of its other Organization Admins and its Organization Contact in
// effect at now.
func (s *Store) AdminMemberships(ctx context.Context, user identity.UserID, now time.Time) ([]identity.AdminMembership, error) {
	var memberships []identity.AdminMembership
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectAdminMemberships, string(user), now)
		if err != nil {
			return err
		}
		memberships, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (identity.AdminMembership, error) {
			var membership identity.AdminMembership
			var emails []string
			err := row.Scan(&membership.Membership, &membership.Organization, &membership.OrganizationName, &emails)
			for _, email := range emails {
				membership.Notify = append(membership.Notify, identity.Email(email))
			}
			return membership, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read admin memberships: %w", err)
	}
	return memberships, nil
}

// StartHold stores an Admin Recovery Hold and its Audit Record in one transaction.
func (s *Store) StartHold(ctx context.Context, hold identity.HoldStart) error {
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, insertHold, hold.Token[:], hold.Membership, hold.Until); err != nil {
			return err
		}
		return insertRecord(ctx, tx, audit.Record{ID: hold.RecordID, Actor: hold.User,
			Action: audit.ActionAdminRecoveryHoldStarted, OrganizationID: hold.Organization, OccurredAt: hold.At})
	})
	if err != nil {
		return fmt.Errorf("start hold: %w", err)
	}
	return nil
}

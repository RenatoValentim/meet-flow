package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	insertOrganization = `INSERT INTO organizations (id, name, time_zone, contact_email, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`
	insertAuditRecord = `INSERT INTO audit_records (id, actor_user_id, action, organization_id, occurred_at)
		VALUES ($1, $2, $3, NULLIF($4, '')::uuid, $5)`
	selectActorAuditRecords = `SELECT id::text, actor_user_id::text, action, COALESCE(organization_id::text, ''), occurred_at FROM audit_records WHERE actor_user_id = $1 ORDER BY occurred_at, id`
)

// CreateOrganization stores organization and its Audit Record in one transaction.
func (s *Store) CreateOrganization(
	ctx context.Context, organization organizations.Organization, record audit.Record,
) error {
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertOrganization, string(organization.ID), organization.Name,
			organization.TimeZone, string(organization.ContactEmail), string(organization.Status),
			organization.CreatedAt)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, insertAuditRecord, record.ID, string(record.Actor), string(record.Action),
			record.OrganizationID, record.OccurredAt)
		return err
	})
	if err != nil {
		return fmt.Errorf("create organization: %w", err)
	}
	return nil
}

// PlatformAuditRecords returns the Audit Records whose actor is actor, oldest first.
func (s *Store) PlatformAuditRecords(ctx context.Context, actor identity.UserID) ([]audit.Record, error) {
	var records []audit.Record
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectActorAuditRecords, string(actor))
		if err != nil {
			return err
		}
		records, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (audit.Record, error) {
			var record audit.Record
			err := row.Scan(&record.ID, (*string)(&record.Actor), (*string)(&record.Action),
				&record.OrganizationID, &record.OccurredAt)
			return record, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read audit records: %w", err)
	}
	return records, nil
}

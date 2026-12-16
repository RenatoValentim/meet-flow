package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	checkViolation            = "23514"
	auditorNoDepartment       = "auditor_holds_no_department"
	setOrganizationRole       = `UPDATE memberships SET organization_role = NULLIF($2, '') WHERE id = $1 AND status <> 'ended'`
	selectOrganizationRecords = `SELECT id::text, COALESCE(actor_user_id::text, ''), action, occurred_at, COALESCE(meeting_id::text, ''),
		COALESCE(changed_fields, '{}') FROM audit_records
		ORDER BY occurred_at, id`
)

func auditorFailure(err error) error {
	var failure *pgconn.PgError
	if errors.As(err, &failure) && failure.Code == checkViolation && failure.ConstraintName == auditorNoDepartment {
		return directory.ErrAuditorHoldsNoDepartment
	}
	return err
}

// SetOrganizationRole gives the open Membership role, or none when role is empty, with record, within
// the scope of organization. It returns directory.ErrMembershipNotFound or
// directory.ErrAuditorHoldsNoDepartment.
func (s *Store) SetOrganizationRole(
	ctx context.Context, organization organizations.ID, membership directory.MembershipID, role directory.Role, record audit.Record,
) error {
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, setOrganizationRole, string(membership), string(role))
		if err != nil {
			return auditorFailure(err)
		}
		if tag.RowsAffected() != 1 {
			return directory.ErrMembershipNotFound
		}
		return insertRecord(ctx, tx, record)
	})
	if err != nil {
		return fmt.Errorf("set organization role: %w", err)
	}
	return nil
}

// OrganizationAuditRecords returns the Audit Records visible from organization, oldest first.
func (s *Store) OrganizationAuditRecords(ctx context.Context, organization organizations.ID) ([]audit.Record, error) {
	var records []audit.Record
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectOrganizationRecords)
		if err != nil {
			return err
		}
		records, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (audit.Record, error) {
			record := audit.Record{OrganizationID: string(organization)}
			var fields []string
			err := row.Scan(&record.ID, (*string)(&record.Actor), (*string)(&record.Action), &record.OccurredAt,
				&record.MeetingID, &fields)
			record.ChangedFields = audit.ChangedFieldsOf(fields)
			return record, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read organization audit records: %w", err)
	}
	return records, nil
}

package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	insertMemberInvitation = `INSERT INTO invitations
		(id, department_id, organization_id, email, role, token_hash, user_id, invited_by, created_at, expires_at)
		SELECT $1, d.id, d.organization_id, $3, $4, $5, $6, $7, $8, $9 FROM departments d WHERE d.id = $2 AND d.status = 'active'`
	revokePendingInvitation = `UPDATE invitations SET revoked_at = $2
		WHERE id = $1 AND consumed_at IS NULL AND revoked_at IS NULL`
)

// CreateMemberInvitation stores the Invitation to a Department of its Organization and its Audit
// Record in one transaction, within the scope of that Organization. It returns
// organizations.ErrDepartmentNotFound unless the Department is visible from there.
func (s *Store) CreateMemberInvitation(ctx context.Context, invitation directory.NewInvitation, record audit.Record) error {
	err := s.inScope(ctx, activeOrganizationScope(invitation.OrganizationID), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, insertMemberInvitation, string(invitation.ID), string(invitation.DepartmentID),
			string(invitation.Email), string(invitation.Role), invitation.TokenHash[:], string(invitation.UserID),
			string(invitation.InvitedBy), invitation.CreatedAt, invitation.ExpiresAt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return organizations.ErrDepartmentNotFound
		}
		return insertRecord(ctx, tx, record)
	})
	if err != nil {
		return fmt.Errorf("create member invitation: %w", err)
	}
	return nil
}

// RevokePendingInvitation revokes the pending Invitation id and stores record in one transaction,
// within the scope of organization. It returns directory.ErrInvitationNotFound when no pending
// Invitation id is visible from there.
func (s *Store) RevokePendingInvitation(
	ctx context.Context, organization organizations.ID, id directory.InvitationID, record audit.Record,
) error {
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, revokePendingInvitation, string(id), record.OccurredAt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return directory.ErrInvitationNotFound
		}
		return insertRecord(ctx, tx, record)
	})
	if err != nil {
		return fmt.Errorf("revoke pending invitation: %w", err)
	}
	return nil
}

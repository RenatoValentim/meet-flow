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
	lockOrganization  = `SELECT status FROM organizations WHERE id = $1 FOR UPDATE`
	anyLiveInvitation = `SELECT EXISTS (SELECT 1 FROM invitations
		WHERE organization_id = $1 AND consumed_at IS NULL AND revoked_at IS NULL AND expires_at > $2)`
	insertInvitation = `INSERT INTO invitations
		(id, organization_id, email, role, token_hash, user_id, invited_by, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`
	revokeInvitation = `UPDATE invitations SET revoked_at = now() WHERE id = $1 AND consumed_at IS NULL AND revoked_at IS NULL`
	selectInvitation = `SELECT i.id::text, i.organization_id::text, o.name, i.email, i.role, i.user_id::text,
			u.email, i.expires_at, i.consumed_at IS NULL AND i.revoked_at IS NULL, i.proof_hash,
			COALESCE(i.staged_name, ''), COALESCE(i.staged_job_title, ''), i.staged_password_hash, i.staged_sealed_secret,
			COALESCE(d.id::text, ''), COALESCE(d.name, ''), i.appointment
		FROM invitations i
		JOIN organizations o ON o.id = i.organization_id
		JOIN users u ON u.id = i.invited_by
		LEFT JOIN departments d ON d.id = i.department_id
		WHERE i.token_hash = $1`
)

// CreateFirstAdminInvitation stores the Invitation and its Audit Record in one transaction that
// excludes concurrent invitations to the same Organization. It returns
// directory.ErrOrganizationNotFound, directory.ErrOrganizationNotPending, or
// directory.ErrInvitationStillValid.
func (s *Store) CreateFirstAdminInvitation(
	ctx context.Context, invitation directory.NewInvitation, record audit.Record,
) error {
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		if err := requirePendingOrganization(ctx, tx, invitation.OrganizationID); err != nil {
			return err
		}
		var live bool
		if err := tx.QueryRow(ctx, anyLiveInvitation, string(invitation.OrganizationID), invitation.CreatedAt).Scan(&live); err != nil {
			return err
		}
		if live {
			return directory.ErrInvitationStillValid
		}
		_, err := tx.Exec(ctx, insertInvitation, string(invitation.ID), string(invitation.OrganizationID),
			string(invitation.Email), string(invitation.Role), invitation.TokenHash[:], string(invitation.UserID),
			string(invitation.InvitedBy), invitation.CreatedAt, invitation.ExpiresAt)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, insertAuditRecord, record.ID, string(record.Actor), string(record.Action),
			record.OrganizationID, record.OccurredAt)
		return err
	})
	if err != nil {
		return fmt.Errorf("create invitation: %w", err)
	}
	return nil
}

func requirePendingOrganization(ctx context.Context, tx pgx.Tx, id organizations.ID) error {
	var status string
	err := tx.QueryRow(ctx, lockOrganization, string(id)).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return directory.ErrOrganizationNotFound
	}
	if err != nil {
		return err
	}
	if organizations.Status(status) != organizations.StatusPending {
		return directory.ErrOrganizationNotPending
	}
	return nil
}

// RevokeInvitation ends an Invitation that was never accepted.
func (s *Store) RevokeInvitation(ctx context.Context, id directory.InvitationID) error {
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, revokeInvitation, string(id))
		return err
	})
	if err != nil {
		return fmt.Errorf("revoke invitation: %w", err)
	}
	return nil
}

// FindInvitation returns the Invitation whose token has this hash, or identity.ErrNotFound.
func (s *Store) FindInvitation(ctx context.Context, hash identity.TokenHash) (directory.StoredInvitation, error) {
	var found directory.StoredInvitation
	var expiresAt time.Time
	var proof, sealed []byte
	var name, title string
	var passwordHash *string
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectInvitation, hash[:]).Scan(
			(*string)(&found.ID), (*string)(&found.OrganizationID), &found.OrganizationName, (*string)(&found.Email),
			(*string)(&found.Role), (*string)(&found.UserID), (*string)(&found.InvitedByEmail), &expiresAt, &found.Usable,
			&proof, &name, &title, &passwordHash, &sealed, (*string)(&found.DepartmentID), &found.DepartmentName,
			&found.Appointment)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return directory.StoredInvitation{}, identity.ErrNotFound
	}
	if err != nil {
		return directory.StoredInvitation{}, fmt.Errorf("select invitation: %w", err)
	}
	found.ExpiresAt = expiresAt
	found.HasProof = proof != nil
	copy(found.ProofHash[:], proof)
	if passwordHash != nil {
		found.Staged = &directory.StagedCredentials{
			Name: name, JobTitle: title, PasswordHash: *passwordHash, SealedSecret: sealed,
		}
	}
	return found, nil
}

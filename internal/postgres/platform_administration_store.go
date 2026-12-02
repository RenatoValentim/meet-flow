package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	emailInUse = `SELECT EXISTS (SELECT 1 FROM users WHERE email = $1)
		OR EXISTS (SELECT 1 FROM platform_admin_invitations WHERE email = $1 AND consumed_at IS NULL AND expires_at > $2)`
	insertPlatformInvitation = `INSERT INTO platform_admin_invitations (token_hash, email, user_id, invited_by, expires_at)
		VALUES ($1, $2, $3, $4, $5)`
	selectPlatformInvitation = `SELECT email, user_id::text, COALESCE(staged_password_hash, ''), staged_secret
		FROM platform_admin_invitations WHERE token_hash = $1 AND consumed_at IS NULL AND expires_at > $2`
	stagePlatformAdmin = `UPDATE platform_admin_invitations SET staged_password_hash = $2, staged_secret = $3
		WHERE token_hash = $1 AND consumed_at IS NULL`
	consumePlatformInvitation = `UPDATE platform_admin_invitations SET consumed_at = $2
		WHERE token_hash = $1 AND consumed_at IS NULL AND expires_at > $2 AND staged_secret IS NOT NULL
		RETURNING email, user_id::text, staged_password_hash, staged_secret`
	insertInvitedPlatformAdmin = `INSERT INTO users (id, email, password_hash, sealed_second_factor_secret, last_accepted_second_factor_step)
		VALUES ($1, $2, $3, $4, $5)`
	insertPlatformAdminRow = `INSERT INTO platform_admins (user_id) VALUES ($1)`
	selectPlatformAdmins   = `SELECT u.id::text, u.email FROM platform_admins a JOIN users u ON u.id = a.user_id ORDER BY u.email`
)

// CreatePlatformAdminInvitation stores a Platform Admin invitation with its Audit Record. It returns
// identity.ErrEmailInUse when the email has a login or a pending invitation.
func (s *Store) CreatePlatformAdminInvitation(ctx context.Context, invitation identity.PlatformAdminInvitation) error {
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		var used bool
		if err := tx.QueryRow(ctx, emailInUse, string(invitation.Email), invitation.At).Scan(&used); err != nil {
			return err
		}
		if used {
			return identity.ErrEmailInUse
		}
		_, err := tx.Exec(ctx, insertPlatformInvitation, invitation.Token[:], string(invitation.Email), string(invitation.UserID),
			string(invitation.InvitedBy), invitation.ExpiresAt)
		if err != nil {
			return err
		}
		return insertRecord(ctx, tx, audit.Record{ID: invitation.RecordID, Actor: invitation.InvitedBy,
			Action: audit.ActionPlatformAdminInvited, OccurredAt: invitation.At})
	})
	if err != nil {
		return fmt.Errorf("create platform admin invitation: %w", err)
	}
	return nil
}

// FindPlatformAdminInvitation returns the unused, unexpired invitation with hash, or identity.ErrNotFound.
func (s *Store) FindPlatformAdminInvitation(ctx context.Context, hash identity.TokenHash, now time.Time) (identity.PendingPlatformAdmin, error) {
	var pending identity.PendingPlatformAdmin
	err := s.pool.QueryRow(ctx, selectPlatformInvitation, hash[:], now).Scan((*string)(&pending.Email), (*string)(&pending.UserID),
		&pending.StagedPassword, &pending.StagedSecret)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.PendingPlatformAdmin{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.PendingPlatformAdmin{}, fmt.Errorf("select platform admin invitation: %w", err)
	}
	return pending, nil
}

// StagePlatformAdmin keeps the password hash and sealed secret on the unused invitation with hash.
func (s *Store) StagePlatformAdmin(ctx context.Context, hash identity.TokenHash, passwordHash string, sealed []byte) error {
	if _, err := s.pool.Exec(ctx, stagePlatformAdmin, hash[:], passwordHash, sealed); err != nil {
		return fmt.Errorf("stage platform admin: %w", err)
	}
	return nil
}

// AcceptPlatformAdmin consumes the invitation, creates the User and Platform Admin, and stores the
// Audit Record, in one transaction. It reports false when the invitation is no longer usable.
func (s *Store) AcceptPlatformAdmin(ctx context.Context, hash identity.TokenHash, now time.Time, step int64, recordID string) (bool, error) {
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		var email, user, password string
		var sealed []byte
		if err := tx.QueryRow(ctx, consumePlatformInvitation, hash[:], now).Scan(&email, &user, &password, &sealed); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, insertInvitedPlatformAdmin, user, email, password, sealed, step); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, insertPlatformAdminRow, user); err != nil {
			return err
		}
		return insertRecord(ctx, tx, audit.Record{ID: recordID, Actor: identity.UserID(user),
			Action: audit.ActionPlatformAdminCreated, OccurredAt: now})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("accept platform admin: %w", err)
	}
	return true, nil
}

// PlatformAdmins lists the Platform Admins ordered by email.
func (s *Store) PlatformAdmins(ctx context.Context) ([]identity.PlatformAdminSummary, error) {
	rows, err := s.pool.Query(ctx, selectPlatformAdmins)
	if err != nil {
		return nil, fmt.Errorf("list platform admins: %w", err)
	}
	admins, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (identity.PlatformAdminSummary, error) {
		var admin identity.PlatformAdminSummary
		err := row.Scan((*string)(&admin.UserID), (*string)(&admin.Email))
		return admin, err
	})
	if err != nil {
		return nil, fmt.Errorf("list platform admins: %w", err)
	}
	return admins, nil
}

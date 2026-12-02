package postgres

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	selectAccount            = `SELECT EXISTS (SELECT 1 FROM users WHERE email = $1)`
	selectPlatformAdminEmail = `SELECT EXISTS (
		SELECT 1 FROM users u JOIN platform_admins a ON a.user_id = u.id WHERE u.email = $1)`
	stageCredentials = `UPDATE invitations
		SET staged_name = $2, staged_job_title = $3, staged_password_hash = $4, staged_sealed_secret = $5
		WHERE id = $1`
)

// HasAccount reports whether a User has this email.
func (s *Store) HasAccount(ctx context.Context, email identity.Email) (bool, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx, selectAccount, string(email)).Scan(&exists); err != nil {
		return false, fmt.Errorf("select account: %w", err)
	}
	return exists, nil
}

// IsPlatformAdminEmail reports whether a Platform Admin has this email.
func (s *Store) IsPlatformAdminEmail(ctx context.Context, email identity.Email) (bool, error) {
	var admin bool
	if err := s.pool.QueryRow(ctx, selectPlatformAdminEmail, string(email)).Scan(&admin); err != nil {
		return false, fmt.Errorf("select platform admin email: %w", err)
	}
	return admin, nil
}

// StageCredentials replaces the credentials staged for the Invitation.
func (s *Store) StageCredentials(
	ctx context.Context, id directory.InvitationID, credentials directory.StagedCredentials,
) error {
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, stageCredentials, string(id), credentials.Name, credentials.JobTitle,
			credentials.PasswordHash, credentials.SealedSecret)
		return err
	})
	if err != nil {
		return fmt.Errorf("stage credentials: %w", err)
	}
	return nil
}

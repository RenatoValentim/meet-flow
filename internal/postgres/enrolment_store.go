package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	stagePendingSecret = `UPDATE users SET pending_second_factor_secret = $2 WHERE id = $1 RETURNING email`
	selectPending      = `SELECT pending_second_factor_secret FROM users WHERE id = $1 AND pending_second_factor_secret IS NOT NULL`
	confirmPending     = `UPDATE users SET sealed_second_factor_secret = pending_second_factor_secret,
			pending_second_factor_secret = NULL, last_accepted_second_factor_step = $2
		WHERE id = $1 AND pending_second_factor_secret IS NOT NULL`
)

// StagePendingSecret keeps sealed as user's pending authenticator secret and returns user's email.
func (s *Store) StagePendingSecret(ctx context.Context, user identity.UserID, sealed []byte) (identity.Email, error) {
	var email identity.Email
	if err := s.pool.QueryRow(ctx, stagePendingSecret, string(user), sealed).Scan((*string)(&email)); err != nil {
		return "", fmt.Errorf("stage pending secret: %w", err)
	}
	return email, nil
}

// PendingSecret returns user's pending authenticator secret, or identity.ErrNoPendingAuthenticator.
func (s *Store) PendingSecret(ctx context.Context, user identity.UserID) ([]byte, error) {
	var sealed []byte
	err := s.pool.QueryRow(ctx, selectPending, string(user)).Scan(&sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, identity.ErrNoPendingAuthenticator
	}
	if err != nil {
		return nil, fmt.Errorf("select pending secret: %w", err)
	}
	return sealed, nil
}

// ConfirmPendingSecret makes user's pending secret their authenticator with step as the last accepted
// one, and reports false when no pending secret remains.
func (s *Store) ConfirmPendingSecret(ctx context.Context, user identity.UserID, step int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, confirmPending, string(user), step)
	if err != nil {
		return false, fmt.Errorf("confirm pending secret: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

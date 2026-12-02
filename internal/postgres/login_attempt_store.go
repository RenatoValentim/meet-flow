package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	insertLoginAttempt = `INSERT INTO login_attempts (token_hash, user_id, expires_at, email_code_hash)
		VALUES ($1, $2, $3, $4)`
	claimTry = `UPDATE login_attempts a
		SET second_factor_tries = a.second_factor_tries + 1
		FROM users u
		WHERE a.token_hash = $1 AND a.expires_at > $2 AND a.second_factor_tries < $3 AND u.id = a.user_id
		RETURNING a.user_id::text, u.email, a.email_code_hash, u.sealed_second_factor_secret,
			u.last_accepted_second_factor_step, a.second_factor_tries`
	acceptStep = `UPDATE users SET last_accepted_second_factor_step = $2
		WHERE id = $1 AND last_accepted_second_factor_step < $2`
	deleteLoginAttempt = `DELETE FROM login_attempts WHERE token_hash = $1`
)

// CreateLoginAttempt stores a login attempt by the hash of its token.
func (s *Store) CreateLoginAttempt(ctx context.Context, attempt identity.NewLoginAttempt) error {
	_, err := s.pool.Exec(ctx, insertLoginAttempt, attempt.Hash[:], string(attempt.User), attempt.ExpiresAt,
		attempt.EmailCodeHash)
	if err != nil {
		return fmt.Errorf("insert login attempt: %w", err)
	}
	return nil
}

// ClaimSecondFactorTry atomically reserves one try of a live attempt, or returns identity.ErrNotFound
// when the attempt is unknown, expired, or has already used maxTries.
func (s *Store) ClaimSecondFactorTry(
	ctx context.Context, hash identity.TokenHash, now time.Time, maxTries int,
) (identity.ClaimedTry, error) {
	var claim identity.ClaimedTry
	err := s.pool.QueryRow(ctx, claimTry, hash[:], now, maxTries).Scan(
		(*string)(&claim.UserID), (*string)(&claim.Email), &claim.EmailCodeHash, &claim.SealedSecret, &claim.LastAcceptedStep, &claim.TriesUsed,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.ClaimedTry{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.ClaimedTry{}, fmt.Errorf("claim try: %w", err)
	}
	return claim, nil
}

// AcceptSecondFactorStep atomically records step and reports false unless it is newer than the last
// accepted step.
func (s *Store) AcceptSecondFactorStep(ctx context.Context, user identity.UserID, step int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, acceptStep, string(user), step)
	if err != nil {
		return false, fmt.Errorf("accept step: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// DeleteLoginAttempt removes a login attempt.
func (s *Store) DeleteLoginAttempt(ctx context.Context, hash identity.TokenHash) error {
	if _, err := s.pool.Exec(ctx, deleteLoginAttempt, hash[:]); err != nil {
		return fmt.Errorf("delete login attempt: %w", err)
	}
	return nil
}

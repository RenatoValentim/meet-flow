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
	insertRecovery = `INSERT INTO password_recoveries (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`
	selectRecovery = `SELECT r.user_id::text, u.email, r.expires_at, u.sealed_second_factor_secret,
			u.last_accepted_second_factor_step, COALESCE(r.staged_password_hash, ''), r.staged_secret
		FROM password_recoveries r JOIN users u ON u.id = r.user_id
		WHERE r.token_hash = $1 AND r.consumed_at IS NULL AND r.expires_at > $2 AND r.tries < $3`
	failRecovery    = `UPDATE password_recoveries SET tries = tries + 1 WHERE token_hash = $1`
	consumeRecovery = `UPDATE password_recoveries SET consumed_at = $2
		WHERE token_hash = $1 AND user_id = $3 AND consumed_at IS NULL AND expires_at > $2`
	storePassword   = `UPDATE users SET password_hash = $2 WHERE id = $1`
	endUserSessions = `DELETE FROM sessions WHERE user_id = $1`
	endUserAttempts = `DELETE FROM login_attempts WHERE user_id = $1`
	replaceSecret   = `UPDATE users SET sealed_second_factor_secret = $2, last_accepted_second_factor_step = $3 WHERE id = $1`
	stageFactor     = `UPDATE password_recoveries SET staged_password_hash = $2, staged_secret = $3
		WHERE token_hash = $1 AND consumed_at IS NULL`
)

var errRecoveryRaced = errors.New("recovery already used")

// CreateRecovery stores a password recovery by the hash of its token.
func (s *Store) CreateRecovery(ctx context.Context, hash identity.TokenHash, user identity.UserID, expiresAt time.Time) error {
	if _, err := s.pool.Exec(ctx, insertRecovery, hash[:], string(user), expiresAt); err != nil {
		return fmt.Errorf("insert recovery: %w", err)
	}
	return nil
}

// FindRecovery returns the unused recovery with hash, unexpired at now and with tries left, or
// identity.ErrNotFound.
func (s *Store) FindRecovery(ctx context.Context, hash identity.TokenHash, now time.Time, maxTries int) (identity.Recovery, error) {
	var recovery identity.Recovery
	err := s.pool.QueryRow(ctx, selectRecovery, hash[:], now, maxTries).Scan((*string)(&recovery.UserID),
		(*string)(&recovery.Email), &recovery.ExpiresAt, &recovery.SealedSecret, &recovery.LastAcceptedStep,
		&recovery.StagedPassword, &recovery.StagedSecret)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.Recovery{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.Recovery{}, fmt.Errorf("select recovery: %w", err)
	}
	return recovery, nil
}

// FailRecovery counts one refused completion of the recovery with hash.
func (s *Store) FailRecovery(ctx context.Context, hash identity.TokenHash) error {
	if _, err := s.pool.Exec(ctx, failRecovery, hash[:]); err != nil {
		return fmt.Errorf("fail recovery: %w", err)
	}
	return nil
}

// CompletePasswordRecovery consumes the recovery, stores the new password and second-factor step, and
// ends every session and login attempt of the User, in one transaction. It reports false when the
// recovery was already used or the step was already accepted.
func (s *Store) CompletePasswordRecovery(ctx context.Context, change identity.NewPassword) (bool, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, consumeRecovery, change.Recovery[:], change.At, string(change.User))
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errRecoveryRaced
		}
		if err := acceptRecoveryStep(ctx, tx, change); err != nil {
			return err
		}
		for _, statement := range []string{endUserSessions, endUserAttempts} {
			if _, err := tx.Exec(ctx, statement, string(change.User)); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, storePassword, string(change.User), change.PasswordHash)
		return err
	})
	if errors.Is(err, errRecoveryRaced) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("complete recovery: %w", err)
	}
	return true, nil
}

func acceptRecoveryStep(ctx context.Context, tx pgx.Tx, change identity.NewPassword) error {
	if change.ReplaceSecret {
		if _, err := tx.Exec(ctx, clearPlatformAuthorization, string(change.User)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, replaceSecret, string(change.User), change.SealedSecret, change.Step)
		return err
	}
	if change.Step == 0 {
		return nil
	}
	tag, err := tx.Exec(ctx, acceptStep, string(change.User), change.Step)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errRecoveryRaced
	}
	return nil
}

// StageRecoveryFactor keeps the hashed password and sealed secret on the unused recovery with hash.
func (s *Store) StageRecoveryFactor(ctx context.Context, hash identity.TokenHash, passwordHash string, sealed []byte) error {
	if _, err := s.pool.Exec(ctx, stageFactor, hash[:], passwordHash, sealed); err != nil {
		return fmt.Errorf("stage recovery factor: %w", err)
	}
	return nil
}

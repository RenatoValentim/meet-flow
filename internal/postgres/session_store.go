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
	promoteAttempt = `WITH consumed AS (
			DELETE FROM login_attempts WHERE token_hash = $1 AND expires_at > $3 RETURNING user_id
		)
		INSERT INTO sessions (token_hash, user_id, expires_at, active_organization_id, second_factor_at)
		SELECT $2, user_id, $4, NULLIF($5, '')::uuid, $3 FROM consumed`
	selectSession = `SELECT s.user_id::text, s.expires_at, COALESCE(m.organization_id::text, ''),
			COALESCE(s.second_factor_at, 'epoch') FROM sessions s
		LEFT JOIN usable_memberships m ON m.user_id = s.user_id AND m.organization_id = s.active_organization_id
		WHERE s.token_hash = $1 AND s.expires_at > $2
			AND NOT EXISTS (SELECT 1 FROM users b WHERE b.id = s.user_id AND b.blocked_at IS NOT NULL)
			AND (EXISTS (SELECT 1 FROM platform_admins a WHERE a.user_id = s.user_id)
				OR EXISTS (SELECT 1 FROM usable_memberships u WHERE u.user_id = s.user_id))`
	deleteSession   = `DELETE FROM sessions WHERE token_hash = $1 AND expires_at > $2`
	endDueOfSession = `UPDATE memberships SET status = 'ended'
		WHERE user_id = (SELECT user_id FROM sessions WHERE token_hash = $1) AND ends_at <= $2 AND status <> 'ended'`
)

// PromoteLoginAttempt atomically consumes a live attempt and creates a session from it, reporting
// false when the attempt is gone or expired.
func (s *Store) PromoteLoginAttempt(
	ctx context.Context, attempt, session identity.TokenHash, now time.Time, started identity.StartedSession,
) (bool, error) {
	tag, err := s.pool.Exec(ctx, promoteAttempt, attempt[:], session[:], now, started.ExpiresAt,
		string(started.ActiveOrganization))
	if err != nil {
		return false, fmt.Errorf("promote attempt: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// FindActiveSession returns the unexpired session with hash whose User can still log in, or
// identity.ErrNotFound. The active Organization is empty unless the User can still work in it.
func (s *Store) FindActiveSession(
	ctx context.Context, hash identity.TokenHash, now time.Time,
) (identity.CurrentSession, error) {
	var session identity.CurrentSession
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, endDueOfSession, hash[:], now); err != nil {
			return err
		}
		return tx.QueryRow(ctx, selectSession, hash[:], now).
			Scan((*string)(&session.UserID), &session.ExpiresAt, (*string)(&session.ActiveOrganization),
				&session.SecondFactorAt)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.CurrentSession{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.CurrentSession{}, fmt.Errorf("select session: %w", err)
	}
	return session, nil
}

// DeleteActiveSession ends the unexpired session with hash and reports whether one existed.
func (s *Store) DeleteActiveSession(ctx context.Context, hash identity.TokenHash, now time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx, deleteSession, hash[:], now)
	if err != nil {
		return false, fmt.Errorf("delete session: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const selectCredentials = `SELECT u.id::text, u.email, u.password_hash,
		CASE WHEN u.sealed_second_factor_secret IS NULL THEN $2 ELSE $3 END FROM users u
	WHERE u.email = $1 AND u.blocked_at IS NULL AND (EXISTS (SELECT 1 FROM platform_admins a WHERE a.user_id = u.id)
		OR EXISTS (SELECT 1 FROM usable_memberships m WHERE m.user_id = u.id))`

const endDueOfEmail = `UPDATE memberships SET status = 'ended'
	WHERE user_id = (SELECT id FROM users WHERE email = $1) AND ends_at <= $2 AND status <> 'ended'`

// FindCredentials ends the User's Memberships whose end date is due at now, then returns the credentials of the User with email who is a Platform Admin or holds
// a usable Membership, or identity.ErrNotFound.
func (s *Store) FindCredentials(ctx context.Context, email identity.Email, now time.Time) (identity.Credentials, error) {
	var credentials identity.Credentials
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, endDueOfEmail, string(email), now); err != nil {
			return err
		}
		return tx.QueryRow(ctx, selectCredentials, string(email), string(identity.SecondFactorEmailCode),
			string(identity.SecondFactorAuthenticatorApp)).Scan((*string)(&credentials.UserID),
			(*string)(&credentials.Email), &credentials.PasswordHash, (*string)(&credentials.SecondFactor))
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.Credentials{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.Credentials{}, fmt.Errorf("select credentials: %w", err)
	}
	return credentials, nil
}

package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const selectCredentials = `SELECT u.id::text, u.email, u.password_hash,
		CASE WHEN u.sealed_second_factor_secret IS NULL THEN $2 ELSE $3 END FROM users u
	WHERE u.email = $1 AND (EXISTS (SELECT 1 FROM platform_admins a WHERE a.user_id = u.id)
		OR EXISTS (SELECT 1 FROM usable_memberships m WHERE m.user_id = u.id))`

// FindCredentials returns the credentials of the User with email who is a Platform Admin or holds
// a usable Membership, or identity.ErrNotFound.
func (s *Store) FindCredentials(ctx context.Context, email identity.Email) (identity.Credentials, error) {
	var credentials identity.Credentials
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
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

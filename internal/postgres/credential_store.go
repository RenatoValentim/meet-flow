package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const selectCredentials = `SELECT u.id::text, u.password_hash FROM users u
	WHERE u.email = $1 AND (EXISTS (SELECT 1 FROM platform_admins a WHERE a.user_id = u.id)
		OR EXISTS (SELECT 1 FROM usable_memberships m WHERE m.user_id = u.id))`

// FindCredentials returns the credentials of the User with email who is a Platform Admin or holds
// a usable Membership, or identity.ErrNotFound.
func (s *Store) FindCredentials(ctx context.Context, email identity.Email) (identity.Credentials, error) {
	var credentials identity.Credentials
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectCredentials, string(email)).
			Scan((*string)(&credentials.UserID), &credentials.PasswordHash)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.Credentials{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.Credentials{}, fmt.Errorf("select credentials: %w", err)
	}
	return credentials, nil
}

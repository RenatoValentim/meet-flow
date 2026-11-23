package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const selectCredentials = `SELECT u.id::text, u.password_hash
	FROM users u JOIN platform_admins a ON a.user_id = u.id
	WHERE u.email = $1`

// FindCredentials returns the credentials of the Platform Admin with email, or identity.ErrNotFound.
func (s *Store) FindCredentials(ctx context.Context, email identity.Email) (identity.Credentials, error) {
	var credentials identity.Credentials
	err := s.pool.QueryRow(ctx, selectCredentials, string(email)).
		Scan((*string)(&credentials.UserID), &credentials.PasswordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.Credentials{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.Credentials{}, fmt.Errorf("select credentials: %w", err)
	}
	return credentials, nil
}

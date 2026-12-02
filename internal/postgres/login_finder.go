package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const selectLogin = `SELECT id::text, password_hash, sealed_second_factor_secret, last_accepted_second_factor_step
	FROM users WHERE email = $1`

// FindLogin returns the login of email, or identity.ErrNotFound.
func (s *Store) FindLogin(ctx context.Context, email identity.Email) (directory.ExistingLogin, error) {
	var login directory.ExistingLogin
	err := s.pool.QueryRow(ctx, selectLogin, string(email)).Scan((*string)(&login.UserID), &login.PasswordHash,
		&login.SealedSecret, &login.LastAcceptedStep)
	if errors.Is(err, pgx.ErrNoRows) {
		return directory.ExistingLogin{}, identity.ErrNotFound
	}
	if err != nil {
		return directory.ExistingLogin{}, fmt.Errorf("select login: %w", err)
	}
	return login, nil
}

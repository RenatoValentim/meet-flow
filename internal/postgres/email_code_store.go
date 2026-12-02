package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	storeEmailCode = `UPDATE invitations SET code_hash = $2, code_expires_at = $3, code_tries = 0 WHERE id = $1`
	claimCodeTry   = `UPDATE invitations SET code_tries = code_tries + 1
		WHERE id = $1 AND code_hash IS NOT NULL AND code_expires_at > $2 AND code_tries < $3
		RETURNING code_hash`
	confirmEmailCode = `UPDATE invitations SET code_hash = NULL, code_expires_at = NULL, proof_hash = $3
		WHERE id = $1 AND code_hash = $2`
)

// StoreEmailCode replaces the email code of the Invitation and restores its tries.
func (s *Store) StoreEmailCode(
	ctx context.Context, id directory.InvitationID, hash directory.CodeHash, expiresAt time.Time,
) error {
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, storeEmailCode, string(id), hash[:], expiresAt)
		return err
	})
	if err != nil {
		return fmt.Errorf("store email code: %w", err)
	}
	return nil
}

// ClaimEmailCodeTry atomically reserves one try and returns the stored hash. It returns
// identity.ErrNotFound when there is no live code or maxTries were already used.
func (s *Store) ClaimEmailCodeTry(
	ctx context.Context, id directory.InvitationID, now time.Time, maxTries int,
) (directory.CodeHash, error) {
	var raw []byte
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, claimCodeTry, string(id), now, maxTries).Scan(&raw)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return directory.CodeHash{}, identity.ErrNotFound
	}
	if err != nil {
		return directory.CodeHash{}, fmt.Errorf("claim email code try: %w", err)
	}
	var hash directory.CodeHash
	copy(hash[:], raw)
	return hash, nil
}

// ConfirmEmailCode atomically consumes the code when it still has this hash and stores the proof
// hash. It reports whether it did.
func (s *Store) ConfirmEmailCode(
	ctx context.Context, id directory.InvitationID, hash directory.CodeHash, proof identity.TokenHash,
) (bool, error) {
	var confirmed bool
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, confirmEmailCode, string(id), hash[:], proof[:])
		confirmed = tag.RowsAffected() == 1
		return err
	})
	if err != nil {
		return false, fmt.Errorf("confirm email code: %w", err)
	}
	return confirmed, nil
}

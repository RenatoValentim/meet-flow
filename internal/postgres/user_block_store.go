package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	selectUserByEmail = `SELECT id::text FROM users WHERE email = $1`
	blockUser         = `UPDATE users SET blocked_at = CASE WHEN $2::boolean THEN $3::timestamptz END WHERE id = $1`
)

// SetUserBlock blocks or unblocks the User with the email, ending their sessions and login attempts
// when blocking, with a platform Audit Record, in one transaction. It returns
// identity.ErrUserNotFound or identity.ErrSelfBlock.
func (s *Store) SetUserBlock(ctx context.Context, block identity.UserBlock) error {
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		var user string
		err := tx.QueryRow(ctx, selectUserByEmail, string(block.Email)).Scan(&user)
		if errors.Is(err, pgx.ErrNoRows) {
			return identity.ErrUserNotFound
		}
		if err != nil {
			return err
		}
		if identity.UserID(user) == block.By {
			return identity.ErrSelfBlock
		}
		if _, err := tx.Exec(ctx, blockUser, user, block.Blocked, block.At); err != nil {
			return err
		}
		action := audit.ActionUserUnblocked
		if block.Blocked {
			action = audit.ActionUserBlocked
			for _, statement := range []string{endUserSessions, endUserAttempts} {
				if _, err := tx.Exec(ctx, statement, user); err != nil {
					return err
				}
			}
		}
		return insertRecord(ctx, tx, audit.Record{ID: block.RecordID, Actor: block.By, Action: action, OccurredAt: block.At})
	})
	if err != nil {
		return fmt.Errorf("set user block: %w", err)
	}
	return nil
}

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
	selectHoldUntil = `SELECT until FROM admin_recovery_holds WHERE token_hash = $1 AND cancelled_at IS NULL AND until > $2`
	cancelHold      = `UPDATE admin_recovery_holds SET cancelled_at = $2
		WHERE token_hash = $1 AND cancelled_at IS NULL AND until > $2 RETURNING membership_id`
	suspendHeld         = `UPDATE memberships SET status = 'suspended' WHERE id = $1 AND status = 'active'`
	recordHoldCancelled = `INSERT INTO audit_records (id, actor_user_id, action, organization_id, occurred_at)
		SELECT $2, user_id, 'admin_recovery_hold_cancelled', organization_id, $3 FROM memberships WHERE id = $1`
)

// HoldUntil returns when the running, uncancelled hold with hash ends, or identity.ErrNotFound.
func (s *Store) HoldUntil(ctx context.Context, hash identity.TokenHash, now time.Time) (time.Time, error) {
	var until time.Time
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectHoldUntil, hash[:], now).Scan(&until)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, identity.ErrNotFound
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("select hold: %w", err)
	}
	return until, nil
}

// CancelHold cancels the running hold with hash, suspends its Membership, and records it, in one
// transaction. It returns identity.ErrNotFound when no running hold has that hash.
func (s *Store) CancelHold(ctx context.Context, hash identity.TokenHash, now time.Time, recordID string) error {
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		var membership string
		if err := tx.QueryRow(ctx, cancelHold, hash[:], now).Scan(&membership); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, suspendHeld, membership); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, recordHoldCancelled, membership, recordID, now)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("cancel hold: %w", err)
	}
	return nil
}

package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	authorizePlatformRecovery = `UPDATE platform_admins SET recovery_authorized_until = $2, recovery_authorized_by = $3
		WHERE user_id = $1`
	selectPlatformStanding = `SELECT EXISTS (SELECT 1 FROM platform_admins WHERE user_id = $1),
		EXISTS (SELECT 1 FROM platform_admins WHERE user_id = $1 AND recovery_authorized_until > $2
			AND recovery_authorized_by IS DISTINCT FROM user_id)`
	clearPlatformAuthorization = `UPDATE platform_admins SET recovery_authorized_until = NULL, recovery_authorized_by = NULL
		WHERE user_id = $1`
)

// AuthorizePlatformRecovery lets target replace a lost second factor until until, with its Audit
// Record. It reports false when target is not a Platform Admin.
func (s *Store) AuthorizePlatformRecovery(
	ctx context.Context, target, by identity.UserID, until time.Time, recordID string, now time.Time,
) (bool, error) {
	var authorized bool
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, authorizePlatformRecovery, string(target), until, string(by))
		if err != nil || tag.RowsAffected() != 1 {
			return err
		}
		authorized = true
		return insertRecord(ctx, tx, audit.Record{ID: recordID, Actor: by, Action: audit.ActionPlatformRecoveryAuthorized, OccurredAt: now})
	})
	if err != nil {
		return false, fmt.Errorf("authorize platform recovery: %w", err)
	}
	return authorized, nil
}

// PlatformRecoveryStanding reports whether user is a Platform Admin and whether another Platform Admin
// authorized their recovery at now.
func (s *Store) PlatformRecoveryStanding(ctx context.Context, user identity.UserID, now time.Time) (bool, bool, error) {
	var platform, authorized bool
	if err := s.pool.QueryRow(ctx, selectPlatformStanding, string(user), now).Scan(&platform, &authorized); err != nil {
		return false, false, fmt.Errorf("check platform recovery: %w", err)
	}
	return platform, authorized, nil
}

package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	lockPlatformAdmins  = `LOCK TABLE platform_admins IN SHARE ROW EXCLUSIVE MODE`
	anyPlatformAdmin    = `SELECT EXISTS (SELECT 1 FROM platform_admins)`
	insertUser          = `INSERT INTO users (id, email, password_hash, sealed_second_factor_secret) VALUES ($1, $2, $3, $4)`
	insertPlatformAdmin = `INSERT INTO platform_admins (user_id) VALUES ($1)`
)

// CreateFirstPlatformAdmin stores admin in one transaction that excludes concurrent creators. It
// returns identity.ErrPlatformAdminExists when any Platform Admin already exists.
func (s *Store) CreateFirstPlatformAdmin(ctx context.Context, admin identity.NewPlatformAdmin) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lockPlatformAdmins); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, anyPlatformAdmin).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return identity.ErrPlatformAdminExists
		}
		id := string(admin.UserID)
		if _, err := tx.Exec(ctx, insertUser, id, string(admin.Email), admin.PasswordHash, admin.SealedSecret); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, insertPlatformAdmin, id)
		return err
	})
	if err != nil {
		return fmt.Errorf("create first platform admin: %w", err)
	}
	return nil
}

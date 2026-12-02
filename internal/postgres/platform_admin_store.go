package postgres

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const selectPlatformAdmin = `SELECT EXISTS (SELECT 1 FROM platform_admins WHERE user_id = $1)`

// IsPlatformAdmin reports whether user is a Platform Admin.
func (s *Store) IsPlatformAdmin(ctx context.Context, user identity.UserID) (bool, error) {
	var admin bool
	if err := s.pool.QueryRow(ctx, selectPlatformAdmin, string(user)).Scan(&admin); err != nil {
		return false, fmt.Errorf("select platform admin: %w", err)
	}
	return admin, nil
}

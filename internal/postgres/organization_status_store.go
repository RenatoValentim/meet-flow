package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	moveOrganizationStatus = `UPDATE organizations SET status = $3 WHERE id = $1 AND status = $2`
	selectOrganizationSeen = `SELECT EXISTS (SELECT 1 FROM organizations WHERE id = $1)`
)

// MoveOrganizationStatus moves Organization id from status from to status to with record, in platform
// scope. It returns organizations.ErrNotFound or organizations.ErrOrganizationStatusUnchanged.
func (s *Store) MoveOrganizationStatus(
	ctx context.Context, id organizations.ID, from, to organizations.Status, record audit.Record,
) error {
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, moveOrganizationStatus, string(id), string(from), string(to))
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			var seen bool
			if err := tx.QueryRow(ctx, selectOrganizationSeen, string(id)).Scan(&seen); err != nil {
				return err
			}
			if !seen {
				return organizations.ErrNotFound
			}
			return organizations.ErrOrganizationStatusUnchanged
		}
		return insertRecord(ctx, tx, record)
	})
	if err != nil {
		return fmt.Errorf("move organization status: %w", err)
	}
	return nil
}

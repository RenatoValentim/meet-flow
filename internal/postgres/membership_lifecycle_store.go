package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	setMembershipStatus    = `UPDATE memberships SET status = $2 WHERE id = $1 AND status = ANY($3::text[])`
	setMembershipEndDate   = `UPDATE memberships SET ends_at = $2 WHERE id = $1 AND status <> 'ended'`
	selectMembershipStatus = `SELECT status FROM memberships WHERE id = $1`
)

// SetMembershipStatus moves the Membership to status if its status is one of from, with record,
// within the scope of organization. It returns directory.ErrMembershipNotFound or
// directory.ErrMembershipEnded.
func (s *Store) SetMembershipStatus(
	ctx context.Context, organization organizations.ID, membership directory.MembershipID, status directory.MembershipStatus,
	from []directory.MembershipStatus, record audit.Record,
) error {
	allowed := make([]string, 0, len(from))
	for _, state := range from {
		allowed = append(allowed, string(state))
	}
	return s.changeMembership(ctx, organization, membership, record, func(tx pgx.Tx) (int64, error) {
		tag, err := tx.Exec(ctx, setMembershipStatus, string(membership), string(status), allowed)
		return tag.RowsAffected(), err
	})
}

// SetMembershipEndDate sets or clears the end date of an open Membership with record, within the
// scope of organization. It returns directory.ErrMembershipNotFound or directory.ErrMembershipEnded.
func (s *Store) SetMembershipEndDate(
	ctx context.Context, organization organizations.ID, membership directory.MembershipID, endsAt *time.Time, record audit.Record,
) error {
	return s.changeMembership(ctx, organization, membership, record, func(tx pgx.Tx) (int64, error) {
		tag, err := tx.Exec(ctx, setMembershipEndDate, string(membership), endsAt)
		return tag.RowsAffected(), err
	})
}

func (s *Store) changeMembership(
	ctx context.Context, organization organizations.ID, membership directory.MembershipID, record audit.Record,
	change func(tx pgx.Tx) (int64, error),
) error {
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		changed, err := change(tx)
		if err != nil {
			return err
		}
		if changed != 1 {
			return refusedChange(ctx, tx, membership)
		}
		return insertRecord(ctx, tx, record)
	})
	if err != nil {
		return fmt.Errorf("change membership: %w", err)
	}
	return nil
}

func refusedChange(ctx context.Context, tx pgx.Tx, membership directory.MembershipID) error {
	var status string
	err := tx.QueryRow(ctx, selectMembershipStatus, string(membership)).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return directory.ErrMembershipNotFound
	}
	if err != nil {
		return err
	}
	if directory.MembershipStatus(status) == directory.MembershipEnded {
		return directory.ErrMembershipEnded
	}
	return directory.ErrMembershipStatusUnchanged
}

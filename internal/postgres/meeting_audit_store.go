package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const lockMeetingStatus = `SELECT status FROM meetings WHERE id = $1 FOR SHARE`

// recordMeetingChange stores change in tx when the meeting is no longer Scheduled, so that every
// change after recording starts leaves an Audit Record. It locks the meeting row until tx ends, which
// keeps a concurrent start of recording from slipping between the check and the change. A store
// operation that changes a meeting without recording it unconditionally calls it in the same
// transaction as the change.
func recordMeetingChange(ctx context.Context, tx pgx.Tx, change audit.Record) error {
	var status string
	if err := tx.QueryRow(ctx, lockMeetingStatus, change.MeetingID).Scan(&status); err != nil {
		return err
	}
	if meetings.Status(status) == meetings.StatusScheduled {
		return nil
	}
	_, err := tx.Exec(ctx, recordMeeting, change.ID, string(change.Actor), string(change.Action),
		change.OrganizationID, change.OccurredAt, change.MeetingID, audit.FieldNames(change.ChangedFields))
	return err
}

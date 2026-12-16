package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	lockMeetingStatus = `SELECT status FROM meetings WHERE id = $1 FOR SHARE`
	recordMeeting     = `INSERT INTO audit_records (id, actor_user_id, action, organization_id, occurred_at, meeting_id, changed_fields)
		VALUES ($1, NULLIF($2, '')::uuid, $3, $4, $5, $6, $7)`
)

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
	return insertMeetingRecord(ctx, tx, change)
}

func insertMeetingRecord(ctx context.Context, tx pgx.Tx, record audit.Record) error {
	_, err := tx.Exec(ctx, recordMeeting, record.ID, string(record.Actor), string(record.Action),
		record.OrganizationID, record.OccurredAt, record.MeetingID, audit.FieldNames(record.ChangedFields))
	return err
}

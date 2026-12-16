package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const replaceDeviceSecret = `UPDATE recording_devices d SET secret_hash = $2 FROM meetings mt
	WHERE d.meeting_id = mt.id AND mt.id = $1 AND mt.status IN ('recording', 'paused')`

// TakeOverRecording replaces the recording device secret hash of the Recording or Paused meeting and
// stores takeover.Record, in one transaction within the scope of its Organization. It returns
// meetings.ErrMeetingNotFound, or a meetings.StateRefusal of meetings.ErrMeetingNotAcceptingAudio
// naming the current state.
func (s *Store) TakeOverRecording(ctx context.Context, takeover meetings.NewTakeover) error {
	err := s.inScope(ctx, activeOrganizationScope(takeover.Organization), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, replaceDeviceSecret, string(takeover.Meeting), takeover.DeviceSecretHash[:])
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return refusedTransition(ctx, tx, takeover.Meeting, meetings.ErrMeetingNotAcceptingAudio)
		}
		return insertMeetingRecord(ctx, tx, takeover.Record)
	})
	if err != nil {
		return fmt.Errorf("take over recording: %w", err)
	}
	return nil
}

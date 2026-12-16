package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	selectAudioDueForExpiry = `SELECT mt.organization_id::text, mt.id::text FROM meetings mt
		WHERE mt.status = 'recorded' AND mt.audio_state = 'available' AND mt.recorded_at <= $1
		ORDER BY mt.recorded_at, mt.id`
	markAudioExpired = `UPDATE meetings SET audio_state = 'expired' WHERE id = $1 AND status = 'recorded' AND audio_state = 'available'`
)

// AudioDueForExpiry returns the audio of every meeting, in any Organization, that became Recorded at or
// before recordedUntil and whose audio is still Available, oldest first. It reads in the expiry scope,
// which shows only those meetings and nothing else of any Organization.
func (s *Store) AudioDueForExpiry(ctx context.Context, recordedUntil time.Time) ([]meetings.ExpiringAudio, error) {
	var due []meetings.ExpiringAudio
	err := s.inScope(ctx, audioExpiryScope(), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectAudioDueForExpiry, recordedUntil)
		if err != nil {
			return err
		}
		due, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (meetings.ExpiringAudio, error) {
			var audio meetings.ExpiringAudio
			err := row.Scan((*string)(&audio.Organization), (*string)(&audio.Meeting))
			return audio, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("select audio due for expiry: %w", err)
	}
	return due, nil
}

// ExpireAudio marks the Available audio of the meeting as Expired and stores expiry.Record in one
// transaction within the scope of the meeting's Organization. It reports false and stores nothing when the
// meeting does not exist in that Organization or its audio is not Available.
func (s *Store) ExpireAudio(ctx context.Context, expiry meetings.NewExpiry) (bool, error) {
	var expired bool
	err := s.inScope(ctx, activeOrganizationScope(expiry.Organization), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, markAudioExpired, string(expiry.Meeting))
		if err != nil || tag.RowsAffected() != 1 {
			return err
		}
		expired = true
		return insertMeetingRecord(ctx, tx, expiry.Record)
	})
	if err != nil {
		return false, fmt.Errorf("expire audio: %w", err)
	}
	return expired, nil
}

var _ meetings.ExpiryStore = (*Store)(nil)

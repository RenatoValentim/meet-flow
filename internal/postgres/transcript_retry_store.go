package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const retryTranscript = `UPDATE transcripts SET status = 'in_progress', attempts = 0, held_until = NULL, retried_at = retried_at || $2::timestamptz
	WHERE meeting_id = $1 AND status = 'failed' AND (SELECT count(*) FROM unnest(retried_at) AS retried(at) WHERE retried.at > $3) < $4`

// RetryTranscript puts the failed Transcript of the meeting of retry back in progress with no attempt
// counted and stores retry.Record, in one transaction within the scope of its Organization. The meeting is
// locked meanwhile, so its audio is not discarded in between. It reports false and changes nothing when the
// Transcript is not failed, the audio is not Available, or retry.Limit retries happened after retry.Since.
func (s *Store) RetryTranscript(ctx context.Context, retry transcripts.NewRetry) (bool, error) {
	retried := false
	err := s.inScope(ctx, activeOrganizationScope(retry.Organization), func(tx pgx.Tx) error {
		var locked string
		if err := tx.QueryRow(ctx, lockAvailableAudio, string(retry.Meeting)).Scan(&locked); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, retryTranscript, string(retry.Meeting), retry.At, retry.Since, retry.Limit)
		if err != nil || tag.RowsAffected() != 1 {
			return err
		}
		retried = true
		return insertMeetingRecord(ctx, tx, retry.Record)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("retry transcript: %w", err)
	}
	return retried, nil
}

var _ transcripts.RetryStore = (*Store)(nil)

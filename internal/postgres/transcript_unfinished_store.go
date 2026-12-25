package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const (
	heldByJob          = ` WHERE meeting_id = $1 AND job_id = $2 AND status = 'in_progress'`
	releaseTranscript  = `UPDATE transcripts SET held_until = NULL, attempts = attempts - 1` + heldByJob
	postponeTranscript = `UPDATE transcripts SET held_until = $3` + heldByJob
	failTranscript     = `UPDATE transcripts SET status = 'failed', held_until = NULL` + heldByJob
)

// ReleaseTranscript lets another job take the Transcript claim.Job holds at once, and does not count the
// attempt. It changes nothing when claim.Job no longer holds it.
func (s *Store) ReleaseTranscript(ctx context.Context, claim transcripts.Claim) error {
	err := s.inScope(ctx, activeOrganizationScope(claim.Organization), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, releaseTranscript, string(claim.Meeting), claim.Job)
		return err
	})
	if err != nil {
		return fmt.Errorf("release transcript: %w", err)
	}
	return nil
}

// PostponeTranscript lets another job take the Transcript claim.Job holds from until on. It changes nothing
// when claim.Job no longer holds it.
func (s *Store) PostponeTranscript(ctx context.Context, claim transcripts.Claim, until time.Time) error {
	err := s.inScope(ctx, activeOrganizationScope(claim.Organization), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, postponeTranscript, string(claim.Meeting), claim.Job, until)
		return err
	})
	if err != nil {
		return fmt.Errorf("postpone transcript: %w", err)
	}
	return nil
}

// FailTranscript marks the Transcript claim.Job holds as failed. It changes nothing when claim.Job no longer
// holds it.
func (s *Store) FailTranscript(ctx context.Context, claim transcripts.Claim) error {
	err := s.inScope(ctx, activeOrganizationScope(claim.Organization), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, failTranscript, string(claim.Meeting), claim.Job)
		return err
	})
	if err != nil {
		return fmt.Errorf("fail transcript: %w", err)
	}
	return nil
}

var _ transcripts.UnfinishedStore = (*Store)(nil)

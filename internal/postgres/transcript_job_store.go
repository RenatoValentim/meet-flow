package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const (
	insertTranscript         = `INSERT INTO transcripts (meeting_id, status, requested_at) VALUES ($1, 'in_progress', $2)`
	selectWaitingTranscripts = `SELECT t.organization_id::text, t.meeting_id::text FROM transcripts t
		WHERE t.held_until IS NULL OR t.held_until <= $1
		ORDER BY t.requested_at, t.meeting_id`
	claimTranscript = `UPDATE transcripts SET job_id = $2, held_until = $4
		WHERE meeting_id = $1 AND status = 'in_progress' AND (held_until IS NULL OR held_until <= $3)`
	releaseTranscript = `UPDATE transcripts SET held_until = NULL WHERE meeting_id = $1 AND job_id = $2`
	failTranscript    = `UPDATE transcripts SET status = 'failed', held_until = NULL
		WHERE meeting_id = $1 AND job_id = $2 AND status = 'in_progress'`
	deleteUnreadyTranscript = `DELETE FROM transcripts WHERE meeting_id = $1 AND status <> 'ready'`
)

func requestTranscript(ctx context.Context, tx pgx.Tx, meeting meetings.MeetingID, at time.Time) error {
	_, err := tx.Exec(ctx, insertTranscript, string(meeting), at)
	return err
}

// WaitingTranscripts returns the Transcripts of every Organization that are in progress and that no job
// holds at now, oldest first. It reads in the transcription scope, which shows only Transcripts in progress
// and nothing else of any Organization.
func (s *Store) WaitingTranscripts(ctx context.Context, now time.Time) ([]transcripts.Waiting, error) {
	var waiting []transcripts.Waiting
	err := s.inScope(ctx, transcriptionScope(), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectWaitingTranscripts, now)
		if err != nil {
			return err
		}
		waiting, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (transcripts.Waiting, error) {
			var next transcripts.Waiting
			err := row.Scan((*string)(&next.Organization), (*string)(&next.Meeting))
			return next, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("select waiting transcripts: %w", err)
	}
	return waiting, nil
}

// ClaimTranscript makes claim.Job the only job of the Transcript until claim.Until, within the scope of its
// Organization. It reports false and changes nothing when the Transcript is no longer in progress or
// another job holds it at claim.At.
func (s *Store) ClaimTranscript(ctx context.Context, claim transcripts.Claim) (bool, error) {
	claimed := false
	err := s.inScope(ctx, activeOrganizationScope(claim.Organization), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, claimTranscript, string(claim.Meeting), claim.Job, claim.At, claim.Until)
		claimed = tag.RowsAffected() == 1
		return err
	})
	if err != nil {
		return false, fmt.Errorf("claim transcript: %w", err)
	}
	return claimed, nil
}

// ReleaseTranscript lets another job take the Transcript claim.Job holds. It changes nothing when claim.Job
// no longer holds it.
func (s *Store) ReleaseTranscript(ctx context.Context, claim transcripts.Claim) error {
	if err := s.settleTranscript(ctx, claim, releaseTranscript); err != nil {
		return fmt.Errorf("release transcript: %w", err)
	}
	return nil
}

// FailTranscript marks the Transcript claim.Job holds as failed. It changes nothing when claim.Job no longer
// holds it.
func (s *Store) FailTranscript(ctx context.Context, claim transcripts.Claim) error {
	if err := s.settleTranscript(ctx, claim, failTranscript); err != nil {
		return fmt.Errorf("fail transcript: %w", err)
	}
	return nil
}

func (s *Store) settleTranscript(ctx context.Context, claim transcripts.Claim, change string) error {
	return s.inScope(ctx, activeOrganizationScope(claim.Organization), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, change, string(claim.Meeting), claim.Job)
		return err
	})
}

var _ transcripts.JobStore = (*Store)(nil)

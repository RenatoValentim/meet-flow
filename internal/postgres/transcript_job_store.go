package postgres

import (
	"context"
	"errors"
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
	claimTranscript = `UPDATE transcripts SET job_id = $2, held_until = $4, attempts = attempts + 1
		WHERE meeting_id = $1 AND status = 'in_progress' AND (held_until IS NULL OR held_until <= $3) RETURNING attempts`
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
// Organization, and returns the number of the attempt this is. It returns 0 and changes nothing when the
// Transcript is no longer in progress, is put off beyond claim.At, or another job holds it at claim.At.
func (s *Store) ClaimTranscript(ctx context.Context, claim transcripts.Claim) (int, error) {
	attempt := 0
	err := s.inScope(ctx, activeOrganizationScope(claim.Organization), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, claimTranscript, string(claim.Meeting), claim.Job, claim.At, claim.Until).Scan(&attempt)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("claim transcript: %w", err)
	}
	return attempt, nil
}

var _ transcripts.JobStore = (*Store)(nil)

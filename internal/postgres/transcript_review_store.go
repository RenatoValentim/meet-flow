package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const (
	changeReadyTranscript = `UPDATE transcripts SET revision = revision + 1, needs_new_review = needs_new_review OR reviewed_at IS NOT NULL,
		reviewed_by = NULL, reviewed_at = NULL WHERE meeting_id = $1 AND status = 'ready' RETURNING meeting_id::text`
	reviewTranscript = `UPDATE transcripts SET reviewed_by = $2, reviewed_at = $3, needs_new_review = false
		WHERE meeting_id = $1 AND status = 'ready' AND reviewed_at IS NULL AND revision = $4`
)

// startChange locks the ready Transcript of meeting, counts one more revision, and removes the mark that it was
// reviewed. It returns pgx.ErrNoRows when there is no such Transcript.
func startChange(ctx context.Context, tx pgx.Tx, of transcripts.Waiting) error {
	var changed string
	return tx.QueryRow(ctx, changeReadyTranscript, string(of.Meeting)).Scan(&changed)
}

// ReviewTranscript marks the Transcript of review as reviewed by who its Record names, and stores the Record, in
// one transaction within the scope of its Organization. It returns transcripts.ErrTranscriptChanged and
// changes nothing when the Transcript is not ready, is reviewed already, or is no longer at review.Revision.
func (s *Store) ReviewTranscript(ctx context.Context, review transcripts.NewReview) error {
	err := s.inScope(ctx, activeOrganizationScope(review.Organization), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, reviewTranscript, string(review.Meeting), string(review.Record.Actor), review.Record.OccurredAt, review.Revision)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return transcripts.ErrTranscriptChanged
		}
		return insertMeetingRecord(ctx, tx, review.Record)
	})
	if err != nil {
		return fmt.Errorf("review transcript: %w", err)
	}
	return nil
}

func reviewOf(by *string, at *time.Time) *transcripts.Review {
	if at == nil {
		return nil
	}
	review := transcripts.Review{At: *at}
	if by != nil {
		review.By = *by
	}
	return &review
}

var _ transcripts.ReviewStore = (*Store)(nil)

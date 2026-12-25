package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const insertCorrection = `INSERT INTO transcript_corrections (meeting_id, turn, version, sealed_text, corrected_by, corrected_at)
	SELECT $1::uuid, $2::integer, $3::integer, $4::bytea, $5::uuid, $6::timestamptz
	WHERE $3 = 1 + (SELECT COALESCE(max(version), 0) FROM transcript_corrections WHERE meeting_id = $1 AND turn = $2)`

// CorrectTurn stores correction and its Audit Record in one transaction within the scope of its Organization.
// The Transcript is locked meanwhile, so of two corrections of the same version only one is stored. It returns
// transcripts.ErrTurnChanged and stores nothing when correction.Version does not follow the current version of
// the turn, or that Organization has no ready Transcript for the meeting.
func (s *Store) CorrectTurn(ctx context.Context, correction transcripts.TurnCorrection) error {
	err := s.inScope(ctx, activeOrganizationScope(correction.Organization), func(tx pgx.Tx) error {
		var locked string
		if err := tx.QueryRow(ctx, lockReadyTranscript, string(correction.Meeting)).Scan(&locked); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, insertCorrection, string(correction.Meeting), correction.Turn, correction.Version, correction.SealedText,
			string(correction.Record.Actor), correction.Record.OccurredAt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return transcripts.ErrTurnChanged
		}
		return insertMeetingRecord(ctx, tx, correction.Record)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return transcripts.ErrTurnChanged
	}
	if err != nil {
		return fmt.Errorf("correct turn: %w", err)
	}
	return nil
}

var _ transcripts.CorrectionStore = (*Store)(nil)

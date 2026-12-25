package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const insertCorrection = `INSERT INTO transcript_corrections (meeting_id, turn, version, sealed_text, corrected_by, corrected_at,
		start_ms, end_ms, segment, audio_offset_ms, voice, overlapping, unintelligible, removed)
	SELECT $1::uuid, $2::integer, $3::integer, $4::bytea, $5::uuid, $6::timestamptz,
		$7::bigint, $8::bigint, $9::integer, $10::bigint, $11::integer, $12::boolean, $13::boolean, $14::boolean
	WHERE $3 = 1 + (SELECT COALESCE(max(version), 0) FROM transcript_corrections WHERE meeting_id = $1 AND turn = $2)`

// CorrectTurns stores correction and its Audit Record in one transaction within the scope of its Organization.
// The Transcript is locked meanwhile, so of two corrections of the same version only one is stored. It returns
// transcripts.ErrTurnChanged and stores nothing when the version of any of its turns does not follow the
// current one, or that Organization has no ready Transcript for the meeting.
func (s *Store) CorrectTurns(ctx context.Context, correction transcripts.Correction) error {
	err := s.inScope(ctx, activeOrganizationScope(correction.Organization), func(tx pgx.Tx) error {
		var locked string
		if err := tx.QueryRow(ctx, lockReadyTranscript, string(correction.Meeting)).Scan(&locked); err != nil {
			return err
		}
		for _, turn := range correction.Turns {
			if err := storeRevision(ctx, tx, correction, turn); err != nil {
				return err
			}
		}
		return insertMeetingRecord(ctx, tx, correction.Record)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return transcripts.ErrTurnChanged
	}
	if err != nil {
		return fmt.Errorf("correct turns: %w", err)
	}
	return nil
}

func storeRevision(ctx context.Context, tx pgx.Tx, correction transcripts.Correction, turn transcripts.Revision) error {
	tag, err := tx.Exec(ctx, insertCorrection, string(correction.Meeting), turn.Number, turn.Version, turn.SealedText,
		string(correction.Record.Actor), correction.Record.OccurredAt, turn.Start.Milliseconds(), turn.End.Milliseconds(),
		turn.Audio.Segment, turn.Audio.Offset.Milliseconds(), int(turn.Voice), turn.Overlapping, turn.Unintelligible, turn.Removed)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return transcripts.ErrTurnChanged
	}
	return nil
}

var _ transcripts.CorrectionStore = (*Store)(nil)

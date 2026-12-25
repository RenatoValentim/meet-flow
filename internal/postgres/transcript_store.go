package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const (
	lockAvailableAudio = `SELECT id::text FROM meetings WHERE id = $1 AND audio_state = 'available' FOR SHARE`
	completeTranscript = `UPDATE transcripts SET status = 'ready', held_until = NULL, ready_at = $3, voices_need_checking = $4
		WHERE meeting_id = $1 AND job_id = $2 AND status = 'in_progress'`
	insertTurns = `INSERT INTO transcript_turns (meeting_id, position, start_ms, end_ms, voice, sealed_text, overlapping, unintelligible)
		SELECT $1, t.position, t.start_ms, t.end_ms, t.voice, t.sealed_text, t.overlapping, t.unintelligible
		FROM unnest($2::bigint[], $3::bigint[], $4::int[], $5::bytea[], $6::boolean[], $7::boolean[])
			WITH ORDINALITY AS t(start_ms, end_ms, voice, sealed_text, overlapping, unintelligible, position)`
	selectTranscript = `SELECT status, voices_need_checking FROM transcripts WHERE meeting_id = $1`
	selectTurns      = `SELECT start_ms, end_ms, voice, sealed_text, overlapping, unintelligible
		FROM transcript_turns WHERE meeting_id = $1 ORDER BY position`
)

// CompleteTranscript stores the turns of completion, marks the Transcript as ready, and stores
// completion.Record, in one transaction within the scope of its Organization. The meeting is locked
// meanwhile, so its audio is not discarded in between. It reports false and stores nothing when the audio is
// not Available or completion.Claim.Job no longer holds the Transcript.
func (s *Store) CompleteTranscript(ctx context.Context, completion transcripts.Completion) (bool, error) {
	claim, stored := completion.Claim, false
	err := s.inScope(ctx, activeOrganizationScope(claim.Organization), func(tx pgx.Tx) error {
		var locked string
		if err := tx.QueryRow(ctx, lockAvailableAudio, string(claim.Meeting)).Scan(&locked); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, completeTranscript, string(claim.Meeting), claim.Job, completion.At, completion.VoicesNeedChecking)
		if err != nil || tag.RowsAffected() != 1 {
			return err
		}
		if err := storeTurns(ctx, tx, claim.Meeting, completion.Turns); err != nil {
			return err
		}
		stored = true
		return insertMeetingRecord(ctx, tx, completion.Record)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("complete transcript: %w", err)
	}
	return stored, nil
}

func storeTurns(ctx context.Context, tx pgx.Tx, meeting meetings.MeetingID, turns []transcripts.SealedTurn) error {
	starts, ends, voices := make([]int64, len(turns)), make([]int64, len(turns)), make([]int, len(turns))
	texts, overlapping, unintelligible := make([][]byte, len(turns)), make([]bool, len(turns)), make([]bool, len(turns))
	for i, turn := range turns {
		starts[i], ends[i], voices[i] = turn.Start.Milliseconds(), turn.End.Milliseconds(), int(turn.Voice)
		texts[i], overlapping[i], unintelligible[i] = turn.SealedText, turn.Overlapping, turn.Unintelligible
	}
	_, err := tx.Exec(ctx, insertTurns, string(meeting), starts, ends, voices, texts, overlapping, unintelligible)
	return err
}

// FindTranscript returns the Transcript of meeting with its turns in order, within the scope of
// organization, or one with transcripts.StatusUnavailable when that Organization keeps none for it.
func (s *Store) FindTranscript(
	ctx context.Context, organization organizations.ID, meeting meetings.MeetingID,
) (transcripts.StoredTranscript, error) {
	var found transcripts.StoredTranscript
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, selectTranscript, string(meeting)).Scan((*string)(&found.Status), &found.VoicesNeedChecking)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, selectTurns, string(meeting))
		if err != nil {
			return err
		}
		found.Turns, err = pgx.CollectRows(rows, scanTurn)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return transcripts.StoredTranscript{Status: transcripts.StatusUnavailable}, nil
	}
	if err != nil {
		return transcripts.StoredTranscript{}, fmt.Errorf("find transcript: %w", err)
	}
	return found, nil
}

func scanTurn(row pgx.CollectableRow) (transcripts.SealedTurn, error) {
	var turn transcripts.SealedTurn
	var start, end int64
	err := row.Scan(&start, &end, (*int)(&turn.Voice), &turn.SealedText, &turn.Overlapping, &turn.Unintelligible)
	turn.Start, turn.End = time.Duration(start)*time.Millisecond, time.Duration(end)*time.Millisecond
	return turn, err
}

var _ transcripts.Store = (*Store)(nil)

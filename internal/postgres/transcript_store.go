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
	insertTurn = `INSERT INTO transcript_turns
		(meeting_id, position, start_ms, end_ms, segment, audio_offset_ms, voice, sealed_text, overlapping, unintelligible)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`
	selectTranscript = `SELECT status, voices_need_checking, retried_at,
		GREATEST((SELECT max(position) FROM transcript_turns o WHERE o.meeting_id = $1), (SELECT max(turn) FROM transcript_corrections c WHERE c.meeting_id = $1), 0),
		GREATEST((SELECT max(voice) FROM transcript_turns o WHERE o.meeting_id = $1), (SELECT max(voice) FROM transcript_corrections c WHERE c.meeting_id = $1), 0),
		revision, (SELECT m.name FROM memberships m WHERE m.user_id = reviewed_by ORDER BY m.status = 'ended' LIMIT 1), reviewed_at, needs_new_review
		FROM transcripts WHERE meeting_id = $1`
	selectTurns = `SELECT COALESCE(c.turn, t.position), COALESCE(c.version, 0), COALESCE(c.start_ms, t.start_ms) AS starts, COALESCE(c.end_ms, t.end_ms) AS ends,
		COALESCE(c.segment, t.segment), COALESCE(c.audio_offset_ms, t.audio_offset_ms), COALESCE(c.voice, t.voice), COALESCE(c.sealed_text, t.sealed_text),
		COALESCE(c.overlapping, t.overlapping), COALESCE(c.unintelligible, t.unintelligible AND c.version IS NULL)
		FROM (SELECT * FROM transcript_turns WHERE meeting_id = $1) t
		FULL JOIN (SELECT DISTINCT ON (turn) * FROM transcript_corrections WHERE meeting_id = $1 ORDER BY turn, version DESC) c ON c.turn = t.position
		WHERE c.removed IS NOT TRUE ORDER BY starts, ends, 1`
	selectVoiceNames = `SELECT voice, sealed_name FROM transcript_voice_names WHERE meeting_id = $1 ORDER BY voice`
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
	batch := &pgx.Batch{}
	for _, turn := range turns {
		batch.Queue(insertTurn, string(meeting), turn.Number, turn.Start.Milliseconds(), turn.End.Milliseconds(), turn.Audio.Segment,
			turn.Audio.Offset.Milliseconds(), int(turn.Voice), turn.SealedText, turn.Overlapping, turn.Unintelligible)
	}
	return tx.SendBatch(ctx, batch).Close()
}

// FindTranscript returns the Transcript of meeting with its turns in time order, each as its latest
// correction left it, and its named voices, within the scope of organization, or one with transcripts.StatusUnavailable when that Organization keeps none for it.
func (s *Store) FindTranscript(
	ctx context.Context, organization organizations.ID, meeting meetings.MeetingID,
) (transcripts.StoredTranscript, error) {
	var found transcripts.StoredTranscript
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		var reviewer *string
		var reviewedAt *time.Time
		err := tx.QueryRow(ctx, selectTranscript, string(meeting)).Scan((*string)(&found.Status), &found.VoicesNeedChecking, &found.RetriedAt,
			&found.LastTurn, (*int)(&found.LastVoice), &found.Revision, &reviewer, &reviewedAt, &found.NeedsNewReview)
		if err != nil {
			return err
		}
		found.Review = reviewOf(reviewer, reviewedAt)
		rows, err := tx.Query(ctx, selectTurns, string(meeting))
		if err != nil {
			return err
		}
		if found.Turns, err = pgx.CollectRows(rows, scanTurn); err != nil {
			return err
		}
		if rows, err = tx.Query(ctx, selectVoiceNames, string(meeting)); err != nil {
			return err
		}
		found.VoiceNames, err = pgx.CollectRows(rows, scanVoiceName)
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
	var start, end, offset int64
	err := row.Scan(&turn.Number, &turn.Version, &start, &end, &turn.Audio.Segment, &offset, (*int)(&turn.Voice), &turn.SealedText,
		&turn.Overlapping, &turn.Unintelligible)
	turn.Start, turn.End = time.Duration(start)*time.Millisecond, time.Duration(end)*time.Millisecond
	turn.Audio.Offset = time.Duration(offset) * time.Millisecond
	return turn, err
}

var _ transcripts.Store = (*Store)(nil)

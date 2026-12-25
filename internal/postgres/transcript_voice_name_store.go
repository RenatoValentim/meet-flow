package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const (
	lockReadyTranscript = `SELECT meeting_id::text FROM transcripts WHERE meeting_id = $1 AND status = 'ready' FOR UPDATE`
	upsertVoiceName     = `INSERT INTO transcript_voice_names (meeting_id, voice, sealed_name) VALUES ($1, $2, $3)
		ON CONFLICT (meeting_id, voice) DO UPDATE SET sealed_name = EXCLUDED.sealed_name`
	deleteVoiceName = `DELETE FROM transcript_voice_names WHERE meeting_id = $1 AND voice = $2`
)

// ChangeVoiceName replaces the name of a voice of the Transcript of change, or removes it when
// change.SealedName is nil, and stores change.Record, in one transaction within the scope of its Organization.
// The Transcript is locked meanwhile. It changes nothing when that Organization has no ready Transcript for
// the meeting.
func (s *Store) ChangeVoiceName(ctx context.Context, change transcripts.VoiceNameChange) error {
	err := s.inScope(ctx, activeOrganizationScope(change.Organization), func(tx pgx.Tx) error {
		var locked string
		if err := tx.QueryRow(ctx, lockReadyTranscript, string(change.Meeting)).Scan(&locked); err != nil {
			return err
		}
		if err := replaceVoiceName(ctx, tx, change); err != nil {
			return err
		}
		return insertMeetingRecord(ctx, tx, change.Record)
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("change voice name: %w", err)
	}
	return nil
}

func replaceVoiceName(ctx context.Context, tx pgx.Tx, change transcripts.VoiceNameChange) error {
	if change.SealedName == nil {
		_, err := tx.Exec(ctx, deleteVoiceName, string(change.Meeting), int(change.Voice))
		return err
	}
	_, err := tx.Exec(ctx, upsertVoiceName, string(change.Meeting), int(change.Voice), change.SealedName)
	return err
}

func scanVoiceName(row pgx.CollectableRow) (transcripts.SealedVoiceName, error) {
	var named transcripts.SealedVoiceName
	err := row.Scan((*int)(&named.Voice), &named.SealedName)
	return named, err
}

var _ transcripts.VoiceNameStore = (*Store)(nil)

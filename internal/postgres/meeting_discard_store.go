package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	markAudioDiscarded = `UPDATE meetings SET status = 'recorded', audio_state = 'discarded', recorded_at = COALESCE(recorded_at, $2)
		WHERE id = $1 AND (status = 'uploading' OR (status = 'recorded' AND audio_state = 'available'))`
	deleteTranscript    = `DELETE FROM transcripts WHERE meeting_id = $1`
	selectHasTranscript = `SELECT EXISTS (SELECT 1 FROM transcripts WHERE meeting_id = $1)`
)

// DiscardAudio calls deleteFiles and then marks the audio of the Uploading meeting, or of the Recorded
// meeting whose audio is Available, as Discarded, in one transaction within the scope of its
// Organization, which also stores discard.Record. The meeting row is locked before deleteFiles runs, so no
// chunk is accepted and no Transcript is completed meanwhile, and nothing is committed unless deleteFiles
// succeeds. A Transcript that is not ready is deleted with the audio, so no job can deliver it later. A ready one
// is deleted with everything that depends on it, or kept, as discard.Transcript says, and while that is
// undecided meetings.ErrTranscriptUndecided is returned before any file is deleted. A Recorded meeting whose
// audio is already Discarded or Expired is returned unchanged. It returns meetings.ErrMeetingNotFound, or a meetings.StateRefusal of meetings.ErrAudioNotDiscardable naming the current state.
func (s *Store) DiscardAudio(
	ctx context.Context, discard meetings.NewDiscard, deleteFiles func(ctx context.Context) error,
) (meetings.Meeting, error) {
	var discarded meetings.Meeting
	err := s.inScope(ctx, activeOrganizationScope(discard.Organization), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, markAudioDiscarded, string(discard.Meeting), discard.At)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			if err := settleTranscript(ctx, tx, discard); err != nil {
				return err
			}
			if err := deleteFiles(ctx); err != nil {
				return err
			}
			if err := insertMeetingRecord(ctx, tx, discard.Record); err != nil {
				return err
			}
		} else if err := refuseUnlessRecorded(ctx, tx, discard.Meeting); err != nil {
			return err
		}
		discarded, err = scanMeeting(tx.QueryRow(ctx, selectMeeting, string(discard.Meeting)))
		return err
	})
	if err != nil {
		return meetings.Meeting{}, fmt.Errorf("discard audio: %w", err)
	}
	return discarded, nil
}

func settleTranscript(ctx context.Context, tx pgx.Tx, discard meetings.NewDiscard) error {
	if discard.Transcript == meetings.TranscriptErased {
		_, err := tx.Exec(ctx, deleteTranscript, string(discard.Meeting))
		return err
	}
	if _, err := tx.Exec(ctx, deleteUnreadyTranscript, string(discard.Meeting)); err != nil {
		return err
	}
	if discard.Transcript == meetings.TranscriptKept {
		return nil
	}
	var undecided bool
	if err := tx.QueryRow(ctx, selectHasTranscript, string(discard.Meeting)).Scan(&undecided); err != nil {
		return err
	}
	if undecided {
		return meetings.ErrTranscriptUndecided
	}
	return nil
}

func refuseUnlessRecorded(ctx context.Context, tx pgx.Tx, id meetings.MeetingID) error {
	var status string
	err := tx.QueryRow(ctx, meetingStatus, string(id)).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return meetings.ErrMeetingNotFound
	}
	if err != nil {
		return err
	}
	if meetings.Status(status) == meetings.StatusRecorded {
		return nil
	}
	return meetings.StateRefusal{Refusal: meetings.ErrAudioNotDiscardable, Current: meetings.Status(status)}
}

package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	selectDeviceSecretHash = `SELECT secret_hash FROM recording_devices WHERE meeting_id = $1`
	insertChunk            = `INSERT INTO audio_chunks
		(id, meeting_id, segment, number, offset_ms, media_type, size_bytes, checksum, received_at)
		SELECT $1, mt.id, $3, $4, $5, $6, $7, $8, $9 FROM meetings mt
		WHERE mt.id = $2 AND ((mt.status IN ('recording', 'paused') AND NOT EXISTS (
			SELECT 1 FROM recording_segments rs WHERE rs.meeting_id = mt.id AND rs.segment = $3))
			OR (mt.status = 'uploading' AND EXISTS (
			SELECT 1 FROM recording_segments rs WHERE rs.meeting_id = mt.id AND rs.segment = $3 AND $4 <= rs.chunks AND NOT $4 = ANY(rs.missing_chunks))))
		FOR NO KEY UPDATE OF mt
		ON CONFLICT (meeting_id, segment, number) DO NOTHING`
	selectKeptChunk = `SELECT offset_ms, checksum FROM audio_chunks WHERE meeting_id = $1 AND NOT EXISTS (
		SELECT 1 FROM meetings mt WHERE mt.id = audio_chunks.meeting_id AND mt.audio_state = 'discarded')
		AND segment = $2 AND number = $3`
)

// DeviceSecretHash returns the hash of the secret of the device that records the meeting of
// organization, or meetings.ErrNotRecordingDevice when the meeting has none in that Organization.
func (s *Store) DeviceSecretHash(
	ctx context.Context, organization organizations.ID, meeting meetings.MeetingID,
) (meetings.DeviceSecretHash, error) {
	var hash meetings.DeviceSecretHash
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		var stored []byte
		if err := tx.QueryRow(ctx, selectDeviceSecretHash, string(meeting)).Scan(&stored); err != nil {
			return err
		}
		copy(hash[:], stored)
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return meetings.DeviceSecretHash{}, meetings.ErrNotRecordingDevice
	}
	if err != nil {
		return meetings.DeviceSecretHash{}, fmt.Errorf("read recording device: %w", err)
	}
	return hash, nil
}

// AcceptChunk keeps chunk once, within the scope of its Organization. For a new identity it calls save
// in the same transaction and keeps the chunk only if save succeeds. The same identity with the same
// checksum and position is a duplicate and calls nothing. It returns meetings.ErrChunkConflict when the
// identity is kept with another checksum or position, and meetings.ErrMeetingNotFound when the
// Organization has no such meeting.
func (s *Store) AcceptChunk(ctx context.Context, chunk meetings.NewChunk, save func(ctx context.Context) error) (bool, error) {
	duplicate := false
	err := s.inScope(ctx, activeOrganizationScope(chunk.Key.Organization), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, insertChunk, chunk.ID, string(chunk.Key.Meeting), chunk.Key.Segment, chunk.Key.Number,
			chunk.Offset.Milliseconds(), chunk.MediaType, chunk.Size, chunk.Checksum[:], chunk.ReceivedAt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			if err := save(ctx); err != nil {
				return err
			}
			return completeRecording(ctx, tx, chunk.Key.Meeting, chunk.ReceivedAt, chunk.Transcribe)
		}
		duplicate, err = sameChunkKept(ctx, tx, chunk)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("accept chunk: %w", err)
	}
	return duplicate, nil
}

func sameChunkKept(ctx context.Context, tx pgx.Tx, chunk meetings.NewChunk) (bool, error) {
	var offset int64
	var checksum []byte
	err := tx.QueryRow(ctx, selectKeptChunk, string(chunk.Key.Meeting), chunk.Key.Segment, chunk.Key.Number).Scan(&offset, &checksum)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, refusedChunk(ctx, tx, chunk.Key.Meeting)
	}
	if err != nil {
		return false, err
	}
	if offset != chunk.Offset.Milliseconds() || !bytes.Equal(checksum, chunk.Checksum[:]) {
		return false, meetings.ErrChunkConflict
	}
	return true, nil
}

func refusedChunk(ctx context.Context, tx pgx.Tx, id meetings.MeetingID) error {
	var status string
	err := tx.QueryRow(ctx, meetingStatus, string(id)).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return meetings.ErrMeetingNotFound
	}
	if err != nil {
		return err
	}
	return meetings.StateRefusal{Refusal: meetings.ErrChunkNotExpected, Current: meetings.Status(status)}
}

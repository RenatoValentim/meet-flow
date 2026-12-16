package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const selectSegmentChunks = `SELECT c.number, c.media_type, c.size_bytes
	FROM audio_chunks c JOIN recording_segments rs ON rs.meeting_id = c.meeting_id AND rs.segment = c.segment
	WHERE c.meeting_id = $1 AND c.segment = $2
	ORDER BY c.number`

// SegmentChunks returns the chunks held for a declared segment of the meeting of organization, in order
// of chunk number, within the scope of that Organization. A segment the recording never declared, or one
// of another Organization, has none.
func (s *Store) SegmentChunks(
	ctx context.Context, organization organizations.ID, meeting meetings.MeetingID, segment int,
) ([]meetings.StoredChunk, error) {
	var chunks []meetings.StoredChunk
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectSegmentChunks, string(meeting), segment)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var chunk meetings.StoredChunk
			if err := rows.Scan(&chunk.Number, &chunk.MediaType, &chunk.Size); err != nil {
				return err
			}
			chunks = append(chunks, chunk)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("read segment chunks: %w", err)
	}
	return chunks, nil
}

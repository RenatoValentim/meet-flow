package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const selectSegmentPlaces = `SELECT rs.segment, min(c.offset_ms), rs.end_offset_ms
	FROM recording_segments rs JOIN audio_chunks c ON c.meeting_id = rs.meeting_id AND c.segment = rs.segment
	WHERE rs.meeting_id = $1 GROUP BY rs.segment, rs.end_offset_ms ORDER BY rs.segment`

// SegmentPlaces returns where every declared segment of the meeting of organization is, in order, within
// the scope of that Organization. A segment starts at its first chunk held and ends where the finish
// declared; a segment with no chunk held yet is left out.
func (s *Store) SegmentPlaces(
	ctx context.Context, organization organizations.ID, meeting meetings.MeetingID,
) ([]meetings.SegmentPlace, error) {
	var places []meetings.SegmentPlace
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectSegmentPlaces, string(meeting))
		if err != nil {
			return err
		}
		places, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (meetings.SegmentPlace, error) {
			var place meetings.SegmentPlace
			var start, end int64
			err := row.Scan(&place.Segment, &start, &end)
			place.Place = meetings.Span{Start: time.Duration(start) * time.Millisecond, End: time.Duration(end) * time.Millisecond}
			return place, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read segment places: %w", err)
	}
	return places, nil
}

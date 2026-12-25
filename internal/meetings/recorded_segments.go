package meetings

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// SegmentPlace is where one segment is in the recording, counted from the recording start.
type SegmentPlace struct {
	Segment int
	Place   Span
}

// RecordedSegment is one segment of a finished recording: its number, its Place in the recording, counted
// from the recording start, and its audio.
type RecordedSegment struct {
	Number int
	Place  Span
	Audio  SegmentAudio
}

// RecordedSegments returns every segment of the meeting of organization, in order, for the platform's own
// work on the recording. It checks no person's access, so no request made by a person may call it. It
// returns ErrMeetingNotFound, a StateRefusal of ErrMeetingNotRecorded, ErrAudioExpired, or
// ErrAudioDiscarded.
func (s *Service) RecordedSegments(ctx context.Context, organization organizations.ID, meeting MeetingID) ([]RecordedSegment, error) {
	found, err := s.Store.FindMeeting(ctx, organization, meeting)
	if err != nil {
		return nil, fmt.Errorf("find meeting: %w", err)
	}
	if err := checkAudioAvailable(found); err != nil {
		return nil, err
	}
	places, err := s.Chunks.SegmentPlaces(ctx, organization, meeting)
	if err != nil {
		return nil, fmt.Errorf("read segment places: %w", err)
	}
	segments := make([]RecordedSegment, 0, len(places))
	for _, place := range places {
		audio, err := s.segmentAudio(ctx, organization, meeting, place.Segment)
		if err != nil {
			return nil, err
		}
		segments = append(segments, RecordedSegment{Number: place.Segment, Place: place.Place, Audio: audio})
	}
	return segments, nil
}

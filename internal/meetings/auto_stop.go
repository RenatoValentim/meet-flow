package meetings

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// OverdueRecording identifies a Recording or Paused meeting that reached its deadline.
type OverdueRecording struct {
	Organization organizations.ID
	Meeting      MeetingID
}

// HeldChunk is the position of a chunk the platform holds: its segment, its number in the segment, and
// where it starts, counted from the recording start.
type HeldChunk struct {
	Segment int
	Number  int
	Offset  time.Duration
}

// StoppingRecording is what the platform knows when it stops a recording by itself: the User who is the
// Meeting Organizer and every chunk held.
type StoppingRecording struct {
	Organizer identity.UserID
	Chunks    []HeldChunk
}

// AutoStopStore finds the recordings that reached their deadline and reads what they hold.
type AutoStopStore interface {
	// OverdueRecordings returns the Recording and Paused meetings of every Organization whose recording
	// started at or before startedBy, in no particular order.
	OverdueRecordings(ctx context.Context, startedBy time.Time) ([]OverdueRecording, error)
	// RecordingToStop returns the StoppingRecording of the meeting of organization, within the scope of that
	// Organization, or ErrMeetingNotFound.
	RecordingToStop(ctx context.Context, organization organizations.ID, meeting MeetingID) (StoppingRecording, error)
}

// StopOverdue finishes every Recording or Paused meeting whose recording started RecordingLimit or more
// before now, as if its Meeting Organizer finished it, and stores the Audit Record
// audit.ActionRecordingStoppedAutomatically for it. The device never states where its segments end, so
// each segment is declared to hold the chunks up to the highest number held and to end where the audio
// held ends: a chunk still missing in the middle keeps the meeting in Uploading, the audio the device
// still holds past the last chunk held is never accepted, and the meeting never shows as complete for
// audio it does not hold. It returns how many recordings it stopped. A failure on one meeting does not
// keep the others from stopping; all failures are returned together.
func (s *Service) StopOverdue(ctx context.Context) (int, error) {
	now := s.Clock.Now()
	overdue, err := s.AutoStops.OverdueRecordings(ctx, now.Add(-RecordingLimit))
	if err != nil {
		return 0, fmt.Errorf("find overdue recordings: %w", err)
	}
	var failures []error
	stopped := 0
	for _, recording := range overdue {
		if err := s.stopOverdue(ctx, recording, now); err != nil {
			failures = append(failures, fmt.Errorf("stop recording of meeting %s: %w", recording.Meeting, err))
			continue
		}
		stopped++
	}
	return stopped, errors.Join(failures...)
}

func (s *Service) stopOverdue(ctx context.Context, overdue OverdueRecording, now time.Time) error {
	held, err := s.AutoStops.RecordingToStop(ctx, overdue.Organization, overdue.Meeting)
	if err != nil {
		return err
	}
	recordID, err := s.newID()
	if err != nil {
		return err
	}
	_, err = s.Finishing.FinishRecording(ctx, NewFinish{
		Organization: overdue.Organization, Meeting: overdue.Meeting, Segments: DeclarationOf(held.Chunks), At: now,
		Transcribe: s.TranscribeRecordings,
		Record: audit.Record{
			ID: string(recordID), Actor: held.Organizer, Action: audit.ActionRecordingStoppedAutomatically,
			OrganizationID: string(overdue.Organization), OccurredAt: now, MeetingID: string(overdue.Meeting),
		},
	})
	return err
}

// DeclarationOf returns the segments held declares when the device cannot: each segment holds the chunks up
// to the highest number held and ends where the audio held ends, one spacing of its chunks after the last
// one, or one millisecond after it when the segment holds a single chunk. A chunk missing in the middle
// is recorded in Missing: the platform will never get it, so it neither keeps the meeting in Uploading nor
// hides the hole it leaves, and the declaration never claims audio the platform does not hold.
func DeclarationOf(held []HeldChunk) []SegmentDeclaration {
	var declared []SegmentDeclaration
	for _, chunks := range chunksBySegment(held) {
		highest := chunks[len(chunks)-1].Number
		end := slices.MaxFunc(chunks, func(a, b HeldChunk) int { return cmp.Compare(a.Offset, b.Offset) }).Offset
		declared = append(declared, SegmentDeclaration{
			Segment: chunks[0].Segment, Chunks: highest, End: min(RecordingLimit, end+chunkSpacing(chunks)),
			Missing: missingNumbers(chunks),
		})
	}
	return declared
}

func chunksBySegment(held []HeldChunk) [][]HeldChunk {
	sorted := slices.SortedFunc(slices.Values(held), func(a, b HeldChunk) int {
		return cmp.Or(cmp.Compare(a.Segment, b.Segment), cmp.Compare(a.Number, b.Number))
	})
	var segments [][]HeldChunk
	for _, chunk := range sorted {
		last := len(segments) - 1
		if last < 0 || segments[last][0].Segment != chunk.Segment {
			segments = append(segments, nil)
			last++
		}
		segments[last] = append(segments[last], chunk)
	}
	return segments
}

func missingNumbers(chunks []HeldChunk) []int {
	held := make(map[int]bool, len(chunks))
	for _, chunk := range chunks {
		held[chunk.Number] = true
	}
	var missing []int
	for i := range chunks[len(chunks)-1].Number {
		if number := i + 1; !held[number] {
			missing = append(missing, number)
		}
	}
	return missing
}

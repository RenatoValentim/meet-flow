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
// stays missing: the declaration never claims audio the platform does not hold.
func DeclarationOf(held []HeldChunk) []SegmentDeclaration {
	sorted := slices.SortedFunc(slices.Values(held), func(a, b HeldChunk) int {
		return cmp.Or(cmp.Compare(a.Segment, b.Segment), cmp.Compare(a.Offset, b.Offset))
	})
	var declared []SegmentDeclaration
	var previous time.Duration
	step := time.Duration(0)
	for _, chunk := range sorted {
		last := len(declared) - 1
		if last < 0 || declared[last].Segment != chunk.Segment {
			declared = append(declared, SegmentDeclaration{Segment: chunk.Segment})
			step = 0
		} else if spacing := chunk.Offset - previous; spacing > 0 {
			step = min(cmp.Or(step, spacing), spacing)
		}
		last = len(declared) - 1
		declared[last].Chunks = max(declared[last].Chunks, chunk.Number)
		declared[last].End = min(RecordingLimit, chunk.Offset+max(step, time.Millisecond))
		previous = chunk.Offset
	}
	return declared
}

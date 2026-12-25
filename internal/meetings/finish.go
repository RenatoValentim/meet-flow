package meetings

import (
	"context"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// SegmentDeclaration is what the client states about one segment when finishing: how many chunks it
// has, numbered from 1, and where it ends, counted from the recording start like the position of a chunk.
// Missing lists the chunk numbers up to Chunks the platform will never get: only the platform fills it,
// when it closes a segment itself, and a chunk listed there is neither awaited nor accepted.
type SegmentDeclaration struct {
	Segment int
	Chunks  int
	End     time.Duration
	Missing []int
}

// FinishInput is what the caller supplies to finish a recording: every segment of the recording. A
// meeting waits for the declared chunks it does not hold yet.
type FinishInput struct {
	Segments []SegmentDeclaration
}

// Finish finishes the recording of the Recording or Paused meeting of Organization id. input declares
// every segment with its number of chunks and its end, which the platform checks against the chunks it
// holds. The meeting becomes Recorded when it holds every declared chunk, and waits in Uploading until
// they all arrive otherwise. Finishing a meeting already Uploading or Recorded changes nothing and
// creates nothing. It returns ErrMeetingNotFound for a meeting member may not read, ErrFinishDenied
// unless member is a Department Manager of the meeting's Department or its Meeting Organizer still
// a Department Manager or Collaborator there, ErrInvalidFinish, a StateRefusal of
// ErrMeetingNotFinishable naming the current state, ErrDeclarationMismatch, or ErrSegmentEndMismatch. The returned meeting carries
// its RecordingSummary.
func (s *Service) Finish(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, input FinishInput,
) (Meeting, error) {
	actor, found, err := s.readableMeeting(ctx, member, id, rawMeeting)
	if err != nil {
		return Meeting{}, err
	}
	if err := authorize(actor, found, ActionFinish); err != nil {
		return Meeting{}, err
	}
	if err := checkDeclaration(input); err != nil {
		return Meeting{}, err
	}
	if !found.Status.hasStartedRecording() {
		return Meeting{}, StateRefusal{Refusal: ErrMeetingNotFinishable, Current: found.Status}
	}
	record, err := s.meetingRecord(member, found, audit.ActionRecordingFinished)
	if err != nil {
		return Meeting{}, err
	}
	finished, err := s.Finishing.FinishRecording(ctx, NewFinish{
		Organization: id, Meeting: found.ID, Segments: input.Segments, At: s.Clock.Now(), Record: record,
		Transcribe: s.TranscribeRecordings,
	})
	if err != nil {
		return Meeting{}, fmt.Errorf("finish recording: %w", err)
	}
	return s.withRecording(ctx, finished)
}

func checkDeclaration(input FinishInput) error {
	declared := make(map[int]bool, len(input.Segments))
	for _, segment := range input.Segments {
		switch {
		case segment.Segment < 1 || segment.Segment > MaxSegment || declared[segment.Segment]:
			return ErrInvalidFinish
		case segment.Chunks < 1 || segment.Chunks > MaxChunkNumber:
			return ErrInvalidFinish
		case segment.End < time.Millisecond || segment.End > RecordingLimit:
			return ErrInvalidFinish
		}
		declared[segment.Segment] = true
	}
	return nil
}

func (s *Service) withRecording(ctx context.Context, meeting Meeting) (Meeting, error) {
	presentedMeeting, err := presented(meeting)
	if err != nil {
		return Meeting{}, err
	}
	if meeting.Status != StatusUploading && meeting.Status != StatusRecorded {
		return presentedMeeting, nil
	}
	timeline, err := s.Finishing.RecordingTimeline(ctx, meeting.Organization, meeting.ID)
	if err != nil {
		return Meeting{}, fmt.Errorf("read recording timeline: %w", err)
	}
	coverage := CoverageOf(timeline.Segments, timeline.Pauses, timeline.End)
	presentedMeeting.Recording = &RecordingSummary{
		Duration: coverage.Duration, Gaps: coverage.Gaps,
		Complete: meeting.Status == StatusRecorded && coverage.Duration > 0 && len(coverage.Gaps) == 0,
	}
	return presentedMeeting, nil
}

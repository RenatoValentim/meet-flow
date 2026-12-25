package meetings

import (
	"context"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// NewFinish is a finish of recording ready to be stored. At is when the recording was finished and Record
// is the Audit Record of the finish, which holds identifiers only. Transcribe requests a Transcript when the
// finish makes the meeting Recorded.
type NewFinish struct {
	Organization organizations.ID
	Meeting      MeetingID
	Segments     []SegmentDeclaration
	At           time.Time
	Record       audit.Record
	Transcribe   bool
}

// Timeline is what the platform knows about the time of a finished recording, counted from its start:
// where each segment with chunks held begins and ends, the pauses, and End, where the recording ended: the
// moment it was finished, or its deadline when that came first.
type Timeline struct {
	End      time.Duration
	Segments []Span
	Pauses   []Span
}

// FinishStore finishes recordings within the active Organization and reads what they hold.
type FinishStore interface {
	// FinishRecording keeps finish.Segments, closes the open pause at finish.At, and moves the Recording
	// or Paused meeting to Uploading, or straight to Recorded when every declared chunk is held, in one
	// transaction that also stores finish.Record. A meeting already Uploading or Recorded is returned
	// unchanged and nothing is stored. It returns ErrMeetingNotFound, a StateRefusal of
	// ErrMeetingNotFinishable naming the current state, and ErrDeclarationMismatch when a held chunk is not
	// covered by finish.Segments, and ErrSegmentEndMismatch when a segment ends before its last chunk held or
	// after finish.At, in which cases nothing changes.
	FinishRecording(ctx context.Context, finish NewFinish) (Meeting, error)
	// RecordingTimeline returns the Timeline of the finished recording of the meeting.
	RecordingTimeline(ctx context.Context, organization organizations.ID, meeting MeetingID) (Timeline, error)
}

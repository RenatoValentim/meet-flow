package meetings

import "errors"

var (
	// ErrFinishDenied means the caller is neither a Department Manager of the meeting's Department nor its
	// Meeting Organizer still holding a Department Manager or Collaborator Assignment there.
	ErrFinishDenied = errors.New("finish denied")
	// ErrMeetingNotFinishable means the meeting never started recording. It is always wrapped in a
	// StateRefusal that names the current state.
	ErrMeetingNotFinishable = errors.New("meeting not finishable")
	// ErrInvalidFinish means the segments declared at finish are not valid: each segment from 1 to
	// MaxSegment declared once, with from 1 to MaxChunkNumber chunks and an end from 1 millisecond to
	// RecordingLimit after the recording start.
	ErrInvalidFinish = errors.New("invalid finish")
	// ErrDeclarationMismatch means a chunk the platform already holds is not covered by the declared
	// segments: its segment is not declared, or its number is past the declared chunks. Nothing changes.
	ErrDeclarationMismatch = errors.New("declared segments do not match the chunks received")
	// ErrChunkNotExpected means the recording was finished and the chunk is not one it declared. It is
	// always wrapped in a StateRefusal that names the current state.
	ErrChunkNotExpected = errors.New("chunk not expected")
)

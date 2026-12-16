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
	// ErrSegmentEndMismatch means a declared segment ends before the start of the last chunk the platform
	// holds for it, or after the moment of the finish counted from the recording start. Nothing changes.
	ErrSegmentEndMismatch = errors.New("declared segment end does not match the chunks received")
	// ErrDiscardAudioDenied means the caller is not the Meeting Organizer, or no longer holds a Department
	// Manager or Collaborator Assignment in the meeting's Department.
	ErrDiscardAudioDenied = errors.New("discard audio denied")
	// ErrAudioNotDiscardable means the meeting is not Uploading or Recorded, so it holds no finished audio to
	// discard. It is always wrapped in a StateRefusal that names the current state.
	ErrAudioNotDiscardable = errors.New("audio not discardable")
	// ErrChunkNotExpected means the recording was finished and the chunk is not one it declared. It is
	// always wrapped in a StateRefusal that names the current state.
	ErrChunkNotExpected = errors.New("chunk not expected")
)

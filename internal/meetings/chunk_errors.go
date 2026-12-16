package meetings

import "errors"

var (
	// ErrSendAudioDenied means the caller is not the Meeting Organizer, or no longer holds a Department
	// Manager or Collaborator Assignment in the meeting's Department.
	ErrSendAudioDenied = errors.New("send audio denied")
	// ErrNotRecordingDevice means the device secret is missing or is not the one of the device that
	// started the recording, so the recording continues on another device.
	ErrNotRecordingDevice = errors.New("not the recording device")
	// ErrMeetingNotAcceptingAudio means the meeting never started recording, or was cancelled. It is always wrapped
	// in a StateRefusal that names the current state.
	ErrMeetingNotAcceptingAudio = errors.New("meeting not accepting audio")
	// ErrUnsupportedAudioFormat means the media type is neither MediaTypeMP4 nor MediaTypeWebM.
	ErrUnsupportedAudioFormat = errors.New("unsupported audio format")
	// ErrChunkTooLarge means the chunk is larger than MaxChunkBytes.
	ErrChunkTooLarge = errors.New("chunk too large")
	// ErrInvalidChunk means the segment, number, position, checksum, or audio of a chunk is not valid: a
	// segment from 1 to MaxSegment, a number from 1 to MaxChunkNumber, a position of zero or more, a
	// checksum of 64 hexadecimal digits, and at least one byte of audio.
	ErrInvalidChunk = errors.New("invalid chunk")
	// ErrChunkIncomplete means the audio of the chunk could not be read to its end, for example because
	// the connection dropped. Nothing is stored.
	ErrChunkIncomplete = errors.New("chunk incomplete")
	// ErrChunkChecksumMismatch means the SHA-256 of the audio is not the checksum the chunk carries.
	ErrChunkChecksumMismatch = errors.New("chunk checksum mismatch")
	// ErrChunkAfterTimeLimit means the chunk is placed at or after RecordingLimit.
	ErrChunkAfterTimeLimit = errors.New("chunk after the recording time limit")
	// ErrChunkConflict means a chunk with the same identity was kept with other audio or another position.
	ErrChunkConflict = errors.New("chunk conflicts with the one kept")
)

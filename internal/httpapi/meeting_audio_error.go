package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	codeSendAudioDenied       errorCode = "send_audio_denied"
	codeNotRecordingDevice    errorCode = "not_recording_device"
	codeNotAcceptingAudio     errorCode = "meeting_not_accepting_audio"
	codeUnsupportedAudio      errorCode = "unsupported_audio_format"
	codeChunkTooLarge         errorCode = "chunk_too_large"
	codeInvalidChunk          errorCode = "invalid_chunk"
	codeChunkIncomplete       errorCode = "chunk_incomplete"
	codeChunkChecksumMismatch errorCode = "chunk_checksum_mismatch"
	codeChunkAfterTimeLimit   errorCode = "recording_time_limit_reached"
	codeChunkConflict         errorCode = "chunk_conflict"
)

const bytesPerMegabyte = 1 << 20

func classifyAudio(err error) (apiError, bool) {
	switch {
	case errors.Is(err, meetings.ErrSendAudioDenied):
		return apiError{http.StatusForbidden, codeSendAudioDenied,
			"Only the Meeting Organizer sends audio for a recording, and only while placed in the meeting's Department as Manager or " +
				"Collaborator. Ask the Meeting Organizer, or an Organization Admin to restore your place in the Department."}, true
	case errors.Is(err, meetings.ErrNotRecordingDevice):
		return apiError{http.StatusForbidden, codeNotRecordingDevice,
			"This recording continues on another device, so this device cannot send audio to it. " +
				"Send the audio from the device that started the recording."}, true
	case errors.Is(err, meetings.ErrMeetingNotAcceptingAudio):
		return apiError{http.StatusConflict, codeNotAcceptingAudio,
			"A meeting takes audio only while it is recording or paused, and this one is " + currentState(err) + ". Open the meeting to see its state."}, true
	default:
		return classifyChunk(err)
	}
}

func classifyChunk(err error) (apiError, bool) {
	switch {
	case errors.Is(err, meetings.ErrUnsupportedAudioFormat):
		return apiError{http.StatusUnsupportedMediaType, codeUnsupportedAudio,
			"Only AAC audio in MP4 (audio/mp4) and Opus audio in WebM (audio/webm) are accepted, and they are never converted. " +
				"Send the audio as your device recorded it, with its media type in Content-Type."}, true
	case errors.Is(err, meetings.ErrChunkTooLarge):
		return apiError{http.StatusRequestEntityTooLarge, codeChunkTooLarge,
			fmt.Sprintf("A chunk of audio can have at most %d MB. Cut the recording into chunks of a few seconds and send them one by one.",
				meetings.MaxChunkBytes/bytesPerMegabyte)}, true
	case errors.Is(err, meetings.ErrChunkIncomplete):
		return apiError{http.StatusBadRequest, codeChunkIncomplete,
			"The audio did not arrive complete, so nothing was stored. Send the same chunk again."}, true
	case errors.Is(err, meetings.ErrInvalidChunk):
		return apiError{http.StatusBadRequest, codeInvalidChunk,
			fmt.Sprintf("A chunk needs a segment from 1 to %d and a number from 1 to %d in its address, audio of at least one byte as the body, "+
				"its start in milliseconds from the recording start in X-Chunk-Offset-Ms, and the SHA-256 of the audio, as 64 hexadecimal "+
				"digits, in X-Chunk-SHA256.", meetings.MaxSegment, meetings.MaxChunkNumber)}, true
	default:
		return classifyChunkIntegrity(err)
	}
}

func classifyChunkIntegrity(err error) (apiError, bool) {
	switch {
	case errors.Is(err, meetings.ErrChunkChecksumMismatch):
		return apiError{http.StatusUnprocessableEntity, codeChunkChecksumMismatch,
			"The audio does not match its checksum, so nothing was stored. Send the same chunk again."}, true
	case errors.Is(err, meetings.ErrChunkAfterTimeLimit):
		return apiError{http.StatusConflict, codeChunkAfterTimeLimit,
			fmt.Sprintf("A recording takes audio only for its first %d minutes, and this chunk starts after that. "+
				"Finish the recording.", int(meetings.RecordingLimit.Minutes()))}, true
	case errors.Is(err, meetings.ErrChunkConflict):
		return apiError{http.StatusConflict, codeChunkConflict,
			"A different chunk was already kept under this segment and number, and the platform never replaces audio. " +
				"If this is new audio, send it with the next free number."}, true
	default:
		return classifyFinish(err)
	}
}

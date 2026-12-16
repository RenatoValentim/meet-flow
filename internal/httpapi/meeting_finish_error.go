package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	codeFinishDenied        errorCode = "finish_denied"
	codeMeetingNotFinishing errorCode = "meeting_not_finishable"
	codeInvalidFinish       errorCode = "invalid_finish"
	codeDeclarationMismatch errorCode = "recording_declaration_mismatch"
	codeSegmentEndMismatch  errorCode = "recording_segment_end_mismatch"
	codeChunkNotExpected    errorCode = "chunk_not_expected"
)

func classifyFinish(err error) (apiError, bool) {
	switch {
	case errors.Is(err, meetings.ErrFinishDenied):
		return apiError{http.StatusForbidden, codeFinishDenied,
			"Only the Meeting Organizer or a Department Manager of the meeting's Department finishes a recording, and the Organizer " +
				"only while placed there as Manager or Collaborator. Ask one of them, or an Organization Admin to restore your place in " +
				"the Department."}, true
	case errors.Is(err, meetings.ErrMeetingNotFinishable):
		return apiError{http.StatusConflict, codeMeetingNotFinishing,
			"Only a meeting that started recording can be finished, and this one is " + currentState(err) + ". Open the meeting to see its state."}, true
	case errors.Is(err, meetings.ErrInvalidFinish):
		return apiError{http.StatusBadRequest, codeInvalidFinish,
			fmt.Sprintf("Declare each segment of the recording once, with a segment from 1 to %d, from 1 to %d chunks, and where it ends "+
				"in end_offset_ms, from 1 millisecond to %d minutes after the recording start.",
				meetings.MaxSegment, meetings.MaxChunkNumber, int(meetings.RecordingLimit.Minutes()))}, true
	default:
		return classifyFinishIntegrity(err)
	}
}

func classifyFinishIntegrity(err error) (apiError, bool) {
	switch {
	case errors.Is(err, meetings.ErrDeclarationMismatch):
		return apiError{http.StatusConflict, codeDeclarationMismatch,
			"The platform holds a chunk that your segments do not cover. Declare every segment you sent, with at least as many chunks as " +
				"the highest chunk number you sent, and finish again. Nothing was changed."}, true
	case errors.Is(err, meetings.ErrSegmentEndMismatch):
		return apiError{http.StatusConflict, codeSegmentEndMismatch,
			"A segment ends where the platform cannot have its audio: before the start of the last chunk you sent for it, or after " +
				"this moment. Declare in end_offset_ms where each segment really ends, counted from the recording start, and finish " +
				"again. Nothing was changed."}, true
	case errors.Is(err, meetings.ErrChunkNotExpected):
		return apiError{http.StatusConflict, codeChunkNotExpected,
			"This recording was finished and this chunk is not one it declared, so the platform does not take it. The meeting is " +
				currentState(err) + ". Only the chunks that are still missing are accepted."}, true
	default:
		return classifyDiscard(err)
	}
}

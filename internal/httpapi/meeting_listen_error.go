package httpapi

import (
	"errors"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	codeAudioExpired       errorCode = "audio_expired"
	codeAudioDiscarded     errorCode = "audio_discarded"
	codeMeetingNotRecorded errorCode = "meeting_not_recorded"
	codeSegmentNotFound    errorCode = "segment_not_found"
)

func classifyListen(err error) (apiError, bool) {
	switch {
	case errors.Is(err, meetings.ErrAudioExpired):
		return apiError{http.StatusGone, codeAudioExpired,
			"The audio of this meeting was deleted when its retention ended. The meeting itself and its record stay available."}, true
	case errors.Is(err, meetings.ErrAudioDiscarded):
		return apiError{http.StatusGone, codeAudioDiscarded,
			"The Meeting Organizer discarded the audio of this meeting, so it was deleted. The meeting itself and its record stay available."}, true
	case errors.Is(err, meetings.ErrMeetingNotRecorded):
		return apiError{http.StatusConflict, codeMeetingNotRecorded,
			"A meeting has audio to hear only once its recording is finished and complete, and this one is " + currentState(err) +
				". Open the meeting to see its state."}, true
	case errors.Is(err, meetings.ErrSegmentNotFound):
		return apiError{http.StatusNotFound, codeSegmentNotFound,
			"This recording has no such segment. Open the meeting to see the segments its recording holds."}, true
	default:
		return apiError{}, false
	}
}

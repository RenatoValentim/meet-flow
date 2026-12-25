package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const (
	codeTranscriptRetryLimit errorCode = "transcript_retry_limit"
	codeTranscriptionOff     errorCode = "transcription_off"
	codeVoiceNotFound        errorCode = "voice_not_found"
	codeInvalidVoiceName     errorCode = "invalid_voice_name"
)

func classifyTranscript(err error) (apiError, bool) {
	var limit transcripts.RetryLimitError
	switch {
	case errors.As(err, &limit):
		hours := (limit.Wait + time.Hour - 1) / time.Hour
		return apiError{http.StatusTooManyRequests, codeTranscriptRetryLimit,
			fmt.Sprintf("The transcript of a meeting can be retried %d times a day. Try again in %d hour(s).", transcripts.MaxRetriesADay, hours)}, true
	case errors.Is(err, transcripts.ErrTranscriptionOff):
		return apiError{http.StatusConflict, codeTranscriptionOff,
			"Transcription is turned off on this platform. Ask whoever runs the platform to turn it on, then try again."}, true
	case errors.Is(err, transcripts.ErrVoiceNotFound):
		return apiError{http.StatusNotFound, codeVoiceNotFound,
			"This transcript has no such voice. Read the transcript again and pick one of its voices."}, true
	case errors.Is(err, transcripts.ErrInvalidVoiceName):
		return apiError{http.StatusBadRequest, codeInvalidVoiceName,
			fmt.Sprintf("The name of a voice needs 1 to %d characters.", transcripts.MaxVoiceNameLength)}, true
	default:
		return apiError{}, false
	}
}

func transcriptRetryAfter(err error) string {
	var limit transcripts.RetryLimitError
	if !errors.As(err, &limit) {
		return retryAfterSeconds
	}
	return strconv.Itoa(int((limit.Wait + time.Second - 1) / time.Second))
}

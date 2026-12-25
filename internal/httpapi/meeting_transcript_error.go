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
	codeTranscriptNotReady   errorCode = "transcript_not_ready"
	codeTranscriptChanged    errorCode = "transcript_changed"
	codeTurnNotFound         errorCode = "turn_not_found"
	codeTurnChanged          errorCode = "turn_changed"
	codeInvalidTurnText      errorCode = "invalid_turn_text"
	codeInvalidSplit         errorCode = "invalid_split"
	codeTurnsApart           errorCode = "turns_apart"
	codeJoinedTextTooLong    errorCode = "joined_text_too_long"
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
		return classifyCorrection(err)
	}
}

func classifyCorrection(err error) (apiError, bool) {
	switch {
	case errors.Is(err, transcripts.ErrTurnNotFound):
		return apiError{http.StatusNotFound, codeTurnNotFound,
			"This transcript has no such turn. Read the transcript again and pick one of its turns."}, true
	case errors.Is(err, transcripts.ErrTurnChanged):
		return apiError{http.StatusConflict, codeTurnChanged,
			"Somebody corrected this turn after you opened it. Read the transcript again, check the current text, then send yours with the current version."}, true
	case errors.Is(err, transcripts.ErrInvalidTurnText):
		return apiError{http.StatusBadRequest, codeInvalidTurnText,
			fmt.Sprintf("The text of a turn needs 1 to %d characters.", transcripts.MaxTurnTextLength)}, true
	default:
		return classifyTurnChange(err)
	}
}

func classifyTurnChange(err error) (apiError, bool) {
	switch {
	case errors.Is(err, transcripts.ErrInvalidSplit):
		return apiError{http.StatusBadRequest, codeInvalidSplit, "The turn cannot be split there: both parts need text and time. Pick a place between two words."}, true
	case errors.Is(err, transcripts.ErrTurnsApart):
		return apiError{http.StatusConflict, codeTurnsApart,
			"Only a turn and the one right after it, in the same part of the recording, can be joined. Read the transcript again and pick two such turns."}, true
	case errors.Is(err, transcripts.ErrJoinedTextTooLong):
		return apiError{http.StatusConflict, codeJoinedTextTooLong,
			fmt.Sprintf("The two turns together have more than %d characters. Shorten one of them first.", transcripts.MaxTurnTextLength)}, true
	default:
		return classifyReview(err)
	}
}

func classifyReview(err error) (apiError, bool) {
	switch {
	case errors.Is(err, transcripts.ErrNotReady):
		return apiError{http.StatusConflict, codeTranscriptNotReady, "This meeting has no transcript to review. Wait until its text is ready."}, true
	case errors.Is(err, transcripts.ErrTranscriptChanged):
		return apiError{http.StatusConflict, codeTranscriptChanged,
			"Somebody changed the transcript after you opened it. Read it again, check the changes, then mark it as reviewed."}, true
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

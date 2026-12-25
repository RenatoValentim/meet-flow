package transcripts

import (
	"errors"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

// MaxAttempts is how many times the platform tries by itself to make one Transcript (decision D19).
const MaxAttempts = 5

// ErrAttemptsUsedUp means every automatic attempt was started and none ended, as when the platform stops
// abruptly each time.
var ErrAttemptsUsedUp = errors.New("every attempt to transcribe was used up")

func waitAfter(attempt int) time.Duration {
	waits := []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour}
	return waits[min(attempt, len(waits))-1]
}

func isPermanent(cause error) bool {
	var named ServiceError
	if errors.As(cause, &named) {
		return named.Permanent
	}
	for _, permanent := range []error{
		ErrMalformedSpeech, ErrAttemptsUsedUp, meetings.ErrAudioExpired, meetings.ErrAudioDiscarded, meetings.ErrMeetingNotFound,
	} {
		if errors.Is(cause, permanent) {
			return true
		}
	}
	return false
}

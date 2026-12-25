package transcripts

import (
	"context"
	"errors"
	"time"
)

// ErrMalformedSpeech means the speech service returned speech that does not fit the audio it was given.
var ErrMalformedSpeech = errors.New("malformed speech result")

// SpokenTurn is one stretch of speech as the service returns it. Start and End are counted from the start
// of the audio of Segment. Speaker is any value that tells speakers apart.
type SpokenTurn struct {
	Segment        int
	Start          time.Duration
	End            time.Duration
	Speaker        string
	Text           string
	Overlapping    bool
	Unintelligible bool
}

// Speech is what the service heard, in any order. SpeakersMatchAcrossSegments tells that a Speaker value
// means the same person in every segment; otherwise it means that only inside one segment.
type Speech struct {
	Turns                       []SpokenTurn
	SpeakersMatchAcrossSegments bool
}

// SpeechService turns recorded audio into speech.
type SpeechService interface {
	// Transcribe returns the speech of job, and stops when ctx is done. Before it returns, for any reason,
	// nothing of the job is left at the service. A failure the service names is returned as a ServiceError.
	Transcribe(ctx context.Context, job Job) (Speech, error)
}

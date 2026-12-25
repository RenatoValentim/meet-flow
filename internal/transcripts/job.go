package transcripts

import (
	"context"
	"io"
	"time"
)

// LanguageBrazilianPortuguese is the language every recording is transcribed in.
const LanguageBrazilianPortuguese = "pt-BR"

// AudioStream writes audio in the clear, one piece at a time.
type AudioStream interface {
	Stream(ctx context.Context, w io.Writer) error
}

// JobAudio is the audio of one segment of a recording. Number identifies the segment inside the job and
// Length is about how long the audio lasts.
type JobAudio struct {
	Number    int
	MediaType string
	Length    time.Duration
	Audio     AudioStream
}

// Job is everything the speech service receives (decision D16): the audio, its language, and a random
// identifier that means nothing outside the platform. It never names a meeting, an Organization, or a
// person.
type Job struct {
	ID       string
	Language string
	Segments []JobAudio
}

// Package simulatedspeech stands in for a speech service in tests and local runs. It never listens: every
// text it returns says that it is simulated.
package simulatedspeech

import (
	"context"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const (
	turnLength = 10 * time.Second

	firstSpeaker  = "first"
	secondSpeaker = "second"
	thirdSpeaker  = "third"
)

// Service answers every job with made-up turns.
type Service struct{}

// New returns a Service.
func New() Service {
	return Service{}
}

// Transcribe reads the audio of job, discards it, and returns one turn for each ten seconds of it, taking
// turns between three speakers.
func (Service) Transcribe(ctx context.Context, job transcripts.Job) (transcripts.Speech, error) {
	speech := transcripts.Speech{SpeakersMatchAcrossSegments: true}
	for _, segment := range job.Segments {
		if err := segment.Audio.Stream(ctx, io.Discard); err != nil {
			return transcripts.Speech{}, fmt.Errorf("read audio: %w", err)
		}
		for turn := range turnsIn(segment.Length) {
			said, start := len(speech.Turns), time.Duration(turn)*turnLength
			speech.Turns = append(speech.Turns, transcripts.SpokenTurn{
				Segment: segment.Number, Start: start, End: min(start+turnLength, segment.Length),
				Speaker: speakers()[said%len(speakers())],
				Text:    fmt.Sprintf("[Transcrição simulada] Este texto não veio do áudio. Fala número %d.", said+1),
			})
		}
	}
	return speech, nil
}

func turnsIn(length time.Duration) int {
	return int(math.Ceil(length.Seconds() / turnLength.Seconds()))
}

func speakers() []string {
	return []string{firstSpeaker, secondSpeaker, firstSpeaker, thirdSpeaker}
}

var _ transcripts.SpeechService = Service{}

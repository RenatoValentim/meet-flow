package simulatedspeech_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/simulatedspeech"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

type fakeStream struct{ err error }

func (f fakeStream) Stream(context.Context, io.Writer) error { return f.err }

func TestComponentEveryTextSaysThatItIsSimulatedAndTheTurnsCoverTheAudio(t *testing.T) {
	job := transcripts.Job{Segments: []transcripts.JobAudio{
		{Number: 1, Length: 35 * time.Second, Audio: fakeStream{}}, {Number: 4, Length: 3 * time.Second, Audio: fakeStream{}},
	}}

	speech, err := simulatedspeech.New().Transcribe(context.Background(), job)

	if err != nil || len(speech.Turns) != 5 || !speech.SpeakersMatchAcrossSegments {
		t.Fatalf("speech %+v (%v)", speech, err)
	}
	for i, turn := range speech.Turns {
		if !strings.Contains(turn.Text, "simulada") || !strings.HasSuffix(turn.Text, fmt.Sprintf("número %d.", i+1)) {
			t.Errorf("turn %d does not say it is simulated and which one it is: %q", i+1, turn.Text)
		}
	}
	last, other := speech.Turns[3], speech.Turns[4]
	if last.Start != 30*time.Second || last.End != 35*time.Second || last.Segment != 1 || other.Segment != 4 || other.Start != 0 || other.End != 3*time.Second {
		t.Errorf("last turn %+v, other segment %+v", last, other)
	}
	if speech.Turns[0].Speaker != speech.Turns[2].Speaker || speech.Turns[0].Speaker == speech.Turns[1].Speaker {
		t.Errorf("speakers do not take turns: %+v", speech.Turns)
	}
}

func TestComponentAudioThatEndsWithATurnHasNoEmptyTurnAfterIt(t *testing.T) {
	job := transcripts.Job{Segments: []transcripts.JobAudio{{Number: 1, Length: 20 * time.Second, Audio: fakeStream{}}, {Number: 2, Audio: fakeStream{}}}}

	speech, err := simulatedspeech.New().Transcribe(context.Background(), job)

	if err != nil || len(speech.Turns) != 2 || speech.Turns[1].Start != 10*time.Second || speech.Turns[1].End != 20*time.Second {
		t.Fatalf("speech %+v (%v)", speech, err)
	}
}

func TestComponentAudioThatCannotBeReadIsAFailure(t *testing.T) {
	gone := errors.New("file gone")
	job := transcripts.Job{Segments: []transcripts.JobAudio{{Number: 1, Length: time.Second, Audio: fakeStream{err: gone}}}}

	if _, err := simulatedspeech.New().Transcribe(context.Background(), job); !errors.Is(err, gone) {
		t.Fatalf("error %v", err)
	}
}

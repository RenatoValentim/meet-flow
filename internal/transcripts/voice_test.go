package transcripts_test

import (
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

func TestComponentVoicesAreLabelledWithLettersThatNeverRunOut(t *testing.T) {
	for voice, want := range map[transcripts.Voice]string{1: "A", 2: "B", 26: "Z", 27: "AA", 28: "AB", 52: "AZ", 53: "BA", 702: "ZZ", 703: "AAA"} {
		if got := voice.Label(); got != want {
			t.Errorf("voice %d is %q, want %q", voice, got, want)
		}
	}
}

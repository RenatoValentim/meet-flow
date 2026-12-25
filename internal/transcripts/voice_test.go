package transcripts_test

import (
	"errors"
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

func TestComponentOnlyTheLabelOfAVoiceIsReadAsOne(t *testing.T) {
	for label, want := range map[string]transcripts.Voice{"A": 1, "Z": 26, "AA": 27, "AAAA": 18279} {
		if got, err := transcripts.ParseVoice(label); err != nil || got != want {
			t.Errorf("%q is voice %d (%v), want %d", label, got, err, want)
		}
	}
	for _, label := range []string{"", "AAAAA", "a", "1", "A1"} {
		if got, err := transcripts.ParseVoice(label); !errors.Is(err, transcripts.ErrVoiceNotFound) {
			t.Errorf("%q is voice %d (%v)", label, got, err)
		}
	}
}

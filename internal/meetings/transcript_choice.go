package meetings

import (
	"errors"

	"github.com/RenatoValentim/meet-flow/internal/audit"
)

// TranscriptChoice is what the Meeting Organizer chose to do with the Transcript when discarding the audio.
type TranscriptChoice string

const (
	// TranscriptUndecided means no choice was made, which is enough only while there is no text.
	TranscriptUndecided TranscriptChoice = ""
	// TranscriptKept erases only the audio.
	TranscriptKept TranscriptChoice = "keep"
	// TranscriptErased erases the audio and the Transcript, with everything people added to it.
	TranscriptErased TranscriptChoice = "erase"
)

var (
	// ErrInvalidTranscriptChoice means the choice is not one of the TranscriptChoice values.
	ErrInvalidTranscriptChoice = errors.New("invalid transcript choice")
	// ErrTranscriptUndecided means the meeting has a ready Transcript, so discarding the audio needs a choice.
	ErrTranscriptUndecided = errors.New("transcript undecided")
)

// ParseTranscriptChoice returns raw as a TranscriptChoice, or ErrInvalidTranscriptChoice.
func ParseTranscriptChoice(raw string) (TranscriptChoice, error) {
	switch choice := TranscriptChoice(raw); choice {
	case TranscriptUndecided, TranscriptKept, TranscriptErased:
		return choice, nil
	default:
		return TranscriptUndecided, ErrInvalidTranscriptChoice
	}
}

func (c TranscriptChoice) discardAction() audit.Action {
	switch c {
	case TranscriptKept:
		return audit.ActionAudioDiscardedTranscriptKept
	case TranscriptErased:
		return audit.ActionAudioAndTranscriptDiscarded
	default:
		return audit.ActionAudioDiscarded
	}
}

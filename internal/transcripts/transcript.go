// Package transcripts owns Transcripts: how a recording becomes text, and who reads it.
package transcripts

import (
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

// Status tells what became of the Transcript of a meeting.
type Status string

const (
	// StatusUnavailable marks a meeting with no Transcript and none being made.
	StatusUnavailable Status = "unavailable"
	// StatusInProgress marks a Transcript that waits for the speech service or is being made by it.
	StatusInProgress Status = "in_progress"
	// StatusReady marks a Transcript that can be read.
	StatusReady Status = "ready"
	// StatusFailed marks a Transcript the platform could not make.
	StatusFailed Status = "failed"
)

// Turn is one uninterrupted stretch of speech by one voice. Number names it inside its Transcript, and Version
// counts its corrections: 0 is what the service returned. Start and End are counted from the
// recording start, and Audio is where Start is in the recorded audio. Overlapping marks speech with someone
// else speaking at the same time, and Unintelligible speech the service could not understand and nobody
// corrected, whose Text may be empty.
type Turn struct {
	Number         int
	Version        int
	Start          time.Duration
	End            time.Duration
	Audio          AudioPosition
	Voice          Voice
	Text           string
	Overlapping    bool
	Unintelligible bool
}

// Entry is one item of a Transcript in time order: a Turn, or a Gap, audio the platform does not hold.
// Exactly one of them is set.
type Entry struct {
	Turn *Turn
	Gap  *meetings.Span
}

// Transcript is what a person reads. Entries is empty unless Status is StatusReady, and a ready
// Transcript with no turn is a recording with no speech. VoicesNeedChecking tells that one person may
// appear as different voices, because the service could not follow voices between segments. Retry is empty
// unless Status is StatusFailed and the person may edit the meeting. Voices are the voices heard, in the order
// of their labels, and CanCorrect tells whether the person may correct a ready Transcript and mark it as reviewed. Revision counts
// the changes people made. Review is nil while nobody reviewed that revision, and NeedsNewReview tells that a
// change removed an earlier review.
type Transcript struct {
	Status             Status
	Entries            []Entry
	VoicesNeedChecking bool
	Retry              RetryOffer
	Voices             []IdentifiedVoice
	CanCorrect         bool
	Revision           int
	Review             *Review
	NeedsNewReview     bool
}

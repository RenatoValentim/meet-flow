package meetings

import "time"

// AudioState is what became of the audio of a Recorded meeting. The meeting itself always stays readable.
type AudioState string

// AudioAvailable marks audio that can be heard. A meeting is Recorded with it.
const AudioAvailable AudioState = "available"

// AudioExpired marks audio deleted because its retention ended.
const AudioExpired AudioState = "expired"

// AudioDiscarded marks audio deleted because the Meeting Organizer discarded it.
const AudioDiscarded AudioState = "discarded"

// RecordingSummary is what a finished recording holds. Duration is the time its segments cover, Gaps are
// the stretches between segments that no pause explains, counted from the recording start, and Complete
// tells that the meeting is Recorded, holds audio, and has no gap.
type RecordingSummary struct {
	Duration time.Duration
	Gaps     []Span
	Complete bool
}

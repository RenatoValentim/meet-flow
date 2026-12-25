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

// AudioRetention is how long the audio of a meeting is kept after the meeting became Recorded.
const AudioRetention = 30 * 24 * time.Hour

// AudioExpiresAt returns when the audio of the meeting expires, or nil when the meeting holds no
// available audio.
func (m Meeting) AudioExpiresAt() *time.Time {
	if m.AudioState != AudioAvailable || m.RecordedAt == nil {
		return nil
	}
	expires := m.RecordedAt.Add(AudioRetention)
	return &expires
}

func (m Meeting) holdsFinishedAudio() bool {
	return m.Status == StatusUploading || (m.Status == StatusRecorded && m.AudioState == AudioAvailable)
}

// RecordingSummary is what a finished recording holds. Duration is the time its segments cover, Gaps are
// the stretches between segments that no pause explains, counted from the recording start, and Complete
// tells that the meeting is Recorded, holds audio, and has no gap.
type RecordingSummary struct {
	Duration time.Duration
	Gaps     []Span
	Complete bool
}

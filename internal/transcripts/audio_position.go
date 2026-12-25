package transcripts

import "time"

// AudioPosition is a moment in the audio of one segment, counted from where that audio starts, so a turn can
// be heard.
type AudioPosition struct {
	Segment int
	Offset  time.Duration
}

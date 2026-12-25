package meetings

import (
	"crypto/sha256"
	"io"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
)

const (
	// MaxChunkBytes is the largest size of one chunk of audio.
	MaxChunkBytes = 5 << 20
	// MaxSegment is the highest segment number of a recording.
	MaxSegment = 1000
	// MaxChunkNumber is the highest chunk number inside a segment.
	MaxChunkNumber = 100000
	// RecordingLimit is how long after its start a recording takes audio. A chunk placed at or after it
	// is refused.
	RecordingLimit = 90 * time.Minute

	// MediaTypeMP4 is the media type of AAC audio in an MP4 container.
	MediaTypeMP4 = "audio/mp4"
	// MediaTypeWebM is the media type of Opus audio in a WebM container.
	MediaTypeWebM = "audio/webm"

	chunksPerMinute = 120
	chunkRuleScope  = ratelimit.Scope("audio_chunk_membership")
)

// ChunkInput is a chunk of audio sent by the recording device. Segment and Number identify it, Offset is
// where it starts in time, counted from the start of the recording, MediaType is the format of the
// audio, Checksum is the SHA-256 of the audio in hexadecimal, and DeviceSecret is the secret returned
// when recording started. Audio is read only after the sender is checked, and at most MaxChunkBytes
// are accepted.
type ChunkInput struct {
	Segment      int
	Number       int
	Offset       time.Duration
	MediaType    string
	Checksum     string
	DeviceSecret string
	Audio        io.Reader
}

// NewChunk is a chunk ready to be kept. Size is the number of bytes of audio and Checksum their SHA-256.
// Transcribe requests a Transcript when this chunk makes the meeting Recorded.
type NewChunk struct {
	ID         string
	Key        ChunkKey
	Offset     time.Duration
	MediaType  string
	Size       int
	Checksum   [sha256.Size]byte
	ReceivedAt time.Time
	Transcribe bool
}

// ReceivedChunk is the answer to a chunk the platform now holds. Duplicate is true when the same chunk
// was kept before and nothing new was stored. Checksum is in hexadecimal.
type ReceivedChunk struct {
	Key       ChunkKey
	Offset    time.Duration
	MediaType string
	Size      int
	Checksum  string
	Duplicate bool
}

func chunkRule() ratelimit.Rule {
	return ratelimit.Rule{Scope: chunkRuleScope, Limit: chunksPerMinute, Window: time.Minute}
}

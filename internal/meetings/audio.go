package meetings

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// ChunkKey identifies a chunk of audio: the Organization and meeting it belongs to, the segment of the
// recording it is part of, and its number inside the segment.
type ChunkKey struct {
	Organization organizations.ID
	Meeting      MeetingID
	Segment      int
	Number       int
}

// Owner returns the bytes that bind a sealed chunk to its identity. A chunk opens only with the Owner of
// the key it was sealed for, so a stored file swapped with another chunk's file cannot be opened.
func (k ChunkKey) Owner() []byte {
	return fmt.Appendf(nil, "%s/%s/%d/%d", k.Organization, k.Meeting, k.Segment, k.Number)
}

// AudioStore keeps sealed audio outside the database. It never sees audio in the clear.
type AudioStore interface {
	// SaveChunk keeps sealed under key, replacing any earlier value as a whole. It refuses a key whose
	// identifiers are not those the platform generates.
	SaveChunk(ctx context.Context, key ChunkKey, sealed []byte) error
	// OpenChunk returns the sealed chunk kept under key. It refuses a key whose identifiers are not those
	// the platform generates.
	OpenChunk(ctx context.Context, key ChunkKey) ([]byte, error)
	// DeleteMeeting removes every file kept for meeting of organization. It is safe to repeat: a meeting
	// with no files, or whose files were removed before, is not an error. It refuses an identifier that is
	// not one the platform generates.
	DeleteMeeting(ctx context.Context, organization organizations.ID, meeting MeetingID) error
}

// ChunkStore keeps what the platform knows about the chunks of a meeting and about its recording device.
type ChunkStore interface {
	// DeviceSecretHash returns the hash of the secret of the device that records meeting. It returns
	// ErrNotRecordingDevice when the meeting has no recording device.
	DeviceSecretHash(ctx context.Context, organization organizations.ID, meeting MeetingID) (DeviceSecretHash, error)
	// AcceptChunk keeps chunk once. When chunk.Key is new, it calls save inside the same transaction
	// and keeps the chunk only if save succeeds. When the key is already kept with the same checksum and
	// position, it reports duplicate and calls nothing. It returns ErrChunkConflict when the key is kept with
	// another checksum or position, ErrMeetingNotFound for a meeting the Organization does not have, and a
	// StateRefusal of ErrChunkNotExpected naming the current state for a new chunk the meeting no longer
	// takes: once the recording is finished only the declared chunks it does not hold are taken.
	AcceptChunk(ctx context.Context, chunk NewChunk, save func(ctx context.Context) error) (duplicate bool, err error)
	// SegmentChunks returns what the platform keeps of the chunks of a declared segment of the meeting of
	// organization, in order of chunk number. It returns none when the meeting has no such segment in that
	// Organization.
	SegmentChunks(ctx context.Context, organization organizations.ID, meeting MeetingID, segment int) ([]StoredChunk, error)
	// SegmentPlaces returns where every declared segment of the finished recording is, in order of segment,
	// or none when that Organization has no such meeting. A segment starts at its first chunk held and ends
	// where the finish declared.
	SegmentPlaces(ctx context.Context, organization organizations.ID, meeting MeetingID) ([]SegmentPlace, error)
}

// ChunkSealer encrypts a chunk so it opens only for its owner.
type ChunkSealer interface {
	// Seal encrypts plaintext and binds it to owner.
	Seal(plaintext, owner []byte) ([]byte, error)
	// Open decrypts a value sealed for owner. It fails when the value was altered or sealed for another
	// owner.
	Open(sealed, owner []byte) ([]byte, error)
}

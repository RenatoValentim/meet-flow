package meetings

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

var (
	// ErrAudioExpired means the audio of the meeting was deleted because its retention ended.
	ErrAudioExpired = errors.New("audio expired")
	// ErrAudioDiscarded means the audio of the meeting was deleted because the Meeting Organizer discarded it.
	ErrAudioDiscarded = errors.New("audio discarded")
	// ErrMeetingNotRecorded means the meeting holds no audio to hear yet, or never will. It is always
	// wrapped in a StateRefusal that names the current state.
	ErrMeetingNotRecorded = errors.New("meeting not recorded")
	// ErrSegmentNotFound means the recording of the meeting has no such segment.
	ErrSegmentNotFound = errors.New("segment not found")
)

// StoredChunk is what the platform keeps about a chunk it holds: its number inside the segment, the
// media type it was sent with, and its size in bytes before it was sealed.
type StoredChunk struct {
	Number    int
	MediaType string
	Size      int
}

// SegmentAudio is one segment of a recording that can be heard. MediaType is the format of its audio and
// Size the number of bytes Stream writes.
type SegmentAudio struct {
	MediaType string
	Size      int64

	service *Service
	base    ChunkKey
	numbers []int
}

// Stream writes the audio of the segment to w, its chunks joined in order, and holds one chunk in memory
// at a time. It stops at the first chunk that cannot be read, opened, or written.
func (a SegmentAudio) Stream(ctx context.Context, w io.Writer) error {
	for _, number := range a.numbers {
		key := a.base
		key.Number = number
		audio, err := a.service.openChunk(ctx, key)
		if err != nil {
			return err
		}
		if _, err := w.Write(audio); err != nil {
			return fmt.Errorf("write chunk %d: %w", number, err)
		}
	}
	return nil
}

func (s *Service) openChunk(ctx context.Context, key ChunkKey) ([]byte, error) {
	sealed, err := s.Audio.OpenChunk(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("read chunk %d: %w", key.Number, err)
	}
	audio, err := s.Sealer.Open(sealed, key.Owner())
	if err != nil {
		return nil, fmt.Errorf("open chunk %d: %w", key.Number, err)
	}
	return audio, nil
}

// ListenToSegment prepares the audio of one segment of the meeting of Organization id, under the same
// read rule as the meeting: it returns ErrMeetingNotFound for a meeting that does not exist and for one
// member may not read, with the same answer for both. A meeting that is not Recorded gets a StateRefusal
// of ErrMeetingNotRecorded naming its state, and audio that is no longer available gets ErrAudioExpired or
// ErrAudioDiscarded, never any bytes. It returns ErrSegmentNotFound when the recording has no such segment.
func (s *Service) ListenToSegment(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, segment int,
) (SegmentAudio, error) {
	_, found, err := s.readableMeeting(ctx, member, id, rawMeeting)
	if err != nil {
		return SegmentAudio{}, err
	}
	if err := checkAudioAvailable(found); err != nil {
		return SegmentAudio{}, err
	}
	return s.segmentAudio(ctx, id, found.ID, segment)
}

func (s *Service) segmentAudio(ctx context.Context, id organizations.ID, meeting MeetingID, segment int) (SegmentAudio, error) {
	chunks, err := s.Chunks.SegmentChunks(ctx, id, meeting, segment)
	if err != nil {
		return SegmentAudio{}, fmt.Errorf("read segment: %w", err)
	}
	if len(chunks) == 0 {
		return SegmentAudio{}, ErrSegmentNotFound
	}
	audio := SegmentAudio{
		MediaType: chunks[0].MediaType, service: s,
		base: ChunkKey{Organization: id, Meeting: meeting, Segment: segment},
	}
	for _, chunk := range chunks {
		audio.Size += int64(chunk.Size)
		audio.numbers = append(audio.numbers, chunk.Number)
	}
	return audio, nil
}

func checkAudioAvailable(meeting Meeting) error {
	if meeting.Status != StatusRecorded {
		return StateRefusal{Refusal: ErrMeetingNotRecorded, Current: meeting.Status}
	}
	switch meeting.AudioState {
	case AudioAvailable:
		return nil
	case AudioExpired:
		return ErrAudioExpired
	default:
		return ErrAudioDiscarded
	}
}

package meetings

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
)

// ReceiveChunk keeps one chunk of audio sent by the recording device of the meeting of Organization id,
// sealed for its identity, and stores it once: the same chunk sent again succeeds and stores nothing. A
// Recording or Paused meeting takes any chunk. Once the recording was finished only the chunks it
// declared and does not hold yet are taken, so a closed record gets no new audio. It returns ErrMeetingNotFound for a meeting member may not read, ErrSendAudioDenied
// unless member is the Meeting Organizer and still a Department Manager or Collaborator of its
// Department, ErrNotRecordingDevice unless input.DeviceSecret is the one returned when recording started,
// a StateRefusal of ErrMeetingNotAcceptingAudio or, for a chunk the finished recording did not declare,
// of ErrChunkNotExpected, naming the current state, *ratelimit.TooManyError
// after 120 chunks in a minute, ErrInvalidChunk, ErrUnsupportedAudioFormat, ErrChunkTooLarge,
// ErrChunkAfterTimeLimit, ErrChunkChecksumMismatch, or ErrChunkConflict. Nothing is stored for a
// refused chunk.
func (s *Service) ReceiveChunk(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, input ChunkInput,
) (ReceivedChunk, error) {
	actor, found, err := s.readableMeeting(ctx, member, id, rawMeeting)
	if err != nil {
		return ReceivedChunk{}, err
	}
	if err := authorize(actor, found, ActionSendAudio); err != nil {
		return ReceivedChunk{}, err
	}
	if err := s.admitChunk(ctx, id, found, actor.Membership, input.DeviceSecret); err != nil {
		return ReceivedChunk{}, err
	}
	key := ChunkKey{Organization: id, Meeting: found.ID, Segment: input.Segment, Number: input.Number}
	chunk, audio, err := s.readChunk(key, input)
	if err != nil {
		return ReceivedChunk{}, err
	}
	duplicate, err := s.Chunks.AcceptChunk(ctx, chunk, func(ctx context.Context) error { return s.sealAndSave(ctx, key, audio) })
	if err != nil {
		return ReceivedChunk{}, fmt.Errorf("accept chunk: %w", err)
	}
	return ReceivedChunk{
		Key: key, Offset: chunk.Offset, MediaType: chunk.MediaType, Size: chunk.Size,
		Checksum: hex.EncodeToString(chunk.Checksum[:]), Duplicate: duplicate,
	}, nil
}

func (s *Service) admitChunk(
	ctx context.Context, id organizations.ID, found Meeting, membership directory.MembershipID, secret string,
) error {
	if !found.Status.hasStartedRecording() {
		return StateRefusal{Refusal: ErrMeetingNotAcceptingAudio, Current: found.Status}
	}
	stored, err := s.Chunks.DeviceSecretHash(ctx, id, found.ID)
	if err != nil {
		return fmt.Errorf("read recording device: %w", err)
	}
	if secret == "" || !stored.matches(secret) {
		return ErrNotRecordingDevice
	}
	now := s.Clock.Now()
	if deadline, open := found.RecordingDeadline(); open && !now.Before(deadline) {
		return ErrChunkAfterTimeLimit
	}
	if err := ratelimit.Check(ctx, s.Limits, chunkRule(), string(membership), now); err != nil {
		return err
	}
	return ratelimit.Record(ctx, s.Limits, chunkRule(), string(membership), now)
}

func (s *Service) readChunk(key ChunkKey, input ChunkInput) (NewChunk, []byte, error) {
	checksum, err := parseChunkFields(input)
	if err != nil {
		return NewChunk{}, nil, err
	}
	audio, err := io.ReadAll(io.LimitReader(input.Audio, MaxChunkBytes+1))
	if err != nil {
		return NewChunk{}, nil, fmt.Errorf("%w: %w", ErrChunkIncomplete, err)
	}
	if err := checkAudio(audio, checksum); err != nil {
		return NewChunk{}, nil, err
	}
	chunkID, err := s.newID()
	if err != nil {
		return NewChunk{}, nil, err
	}
	return NewChunk{
		ID: string(chunkID), Key: key, Offset: input.Offset, MediaType: input.MediaType, Size: len(audio),
		Checksum: checksum, ReceivedAt: s.Clock.Now(), Transcribe: s.TranscribeRecordings,
	}, audio, nil
}

func (s *Service) sealAndSave(ctx context.Context, key ChunkKey, audio []byte) error {
	sealed, err := s.Sealer.Seal(audio, key.Owner())
	if err != nil {
		return fmt.Errorf("seal chunk: %w", err)
	}
	if err := s.Audio.SaveChunk(ctx, key, sealed); err != nil {
		return fmt.Errorf("save chunk: %w", err)
	}
	return nil
}

func checkAudio(audio []byte, checksum [sha256.Size]byte) error {
	switch {
	case len(audio) > MaxChunkBytes:
		return ErrChunkTooLarge
	case len(audio) == 0:
		return ErrInvalidChunk
	case sha256.Sum256(audio) != checksum:
		return ErrChunkChecksumMismatch
	}
	return nil
}

func parseChunkFields(input ChunkInput) ([sha256.Size]byte, error) {
	var checksum [sha256.Size]byte
	if err := checkPlacement(input); err != nil {
		return checksum, err
	}
	if input.MediaType != MediaTypeMP4 && input.MediaType != MediaTypeWebM {
		return checksum, ErrUnsupportedAudioFormat
	}
	decoded, err := hex.DecodeString(input.Checksum)
	if err != nil || len(decoded) != sha256.Size {
		return checksum, ErrInvalidChunk
	}
	return [sha256.Size]byte(decoded), nil
}

func checkPlacement(input ChunkInput) error {
	switch {
	case input.Segment < 1 || input.Segment > MaxSegment || input.Number < 1 || input.Number > MaxChunkNumber:
		return ErrInvalidChunk
	case input.Offset < 0:
		return ErrInvalidChunk
	case input.Offset >= RecordingLimit:
		return ErrChunkAfterTimeLimit
	}
	return nil
}

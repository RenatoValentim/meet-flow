package meetings_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
)

func TestComponentAChunkThatBreaksALimitIsRefusedWithTheLimitStatedAndNothingIsStored(t *testing.T) {
	big := bytes.Repeat([]byte{1}, meetings.MaxChunkBytes+1)
	cases := map[string]struct {
		change func(in *meetings.ChunkInput)
		want   error
	}{
		"segment zero":       {func(in *meetings.ChunkInput) { in.Segment = 0 }, meetings.ErrInvalidChunk},
		"segment too high":   {func(in *meetings.ChunkInput) { in.Segment = meetings.MaxSegment + 1 }, meetings.ErrInvalidChunk},
		"number zero":        {func(in *meetings.ChunkInput) { in.Number = 0 }, meetings.ErrInvalidChunk},
		"number too high":    {func(in *meetings.ChunkInput) { in.Number = meetings.MaxChunkNumber + 1 }, meetings.ErrInvalidChunk},
		"negative position":  {func(in *meetings.ChunkInput) { in.Offset = -time.Millisecond }, meetings.ErrInvalidChunk},
		"after the deadline": {func(in *meetings.ChunkInput) { in.Offset = meetings.RecordingLimit }, meetings.ErrChunkAfterTimeLimit},
		"ogg":                {func(in *meetings.ChunkInput) { in.MediaType = "audio/ogg" }, meetings.ErrUnsupportedAudioFormat},
		"video":              {func(in *meetings.ChunkInput) { in.MediaType = "video/mp4" }, meetings.ErrUnsupportedAudioFormat},
		"empty":              {func(in *meetings.ChunkInput) { in.Audio = bytes.NewReader(nil) }, meetings.ErrInvalidChunk},
		"too large":          {func(in *meetings.ChunkInput) { in.Audio = bytes.NewReader(big) }, meetings.ErrChunkTooLarge},
		"checksum not hex":   {func(in *meetings.ChunkInput) { in.Checksum = "zz" }, meetings.ErrInvalidChunk},
		"checksum too short": {func(in *meetings.ChunkInput) { in.Checksum = "abcd" }, meetings.ErrInvalidChunk},
		"checksum differs": {func(in *meetings.ChunkInput) {
			sum := sha256.Sum256([]byte("another"))
			in.Checksum = hex.EncodeToString(sum[:])
		}, meetings.ErrChunkChecksumMismatch},
	}
	for name, c := range cases {
		s := newAudioSetting(t, meetings.StatusRecording, organizerIn(directory.RoleCollaborator))
		input := s.input([]byte("audio"))
		c.change(&input)

		_, err := s.receive(input)

		requireError(t, name, err, c.want)
		if len(s.audio.saved) != 0 || len(s.chunks.accepted) != 0 {
			t.Errorf("%s: a refused chunk was stored", name)
		}
	}
}

func TestComponentTheLimitsAreInclusiveAndBothPhoneFormatsAreAccepted(t *testing.T) {
	for _, mediaType := range []string{"audio/webm", "audio/mp4"} {
		s := newAudioSetting(t, meetings.StatusRecording, organizerIn(directory.RoleCollaborator))
		input := s.input(bytes.Repeat([]byte{1}, meetings.MaxChunkBytes))
		input.MediaType, input.Segment, input.Number = mediaType, meetings.MaxSegment, meetings.MaxChunkNumber
		input.Offset = meetings.RecordingLimit - time.Millisecond

		_, err := s.receive(input)

		if err != nil || len(s.chunks.accepted) != 1 {
			t.Errorf("%s: error %v", mediaType, err)
		}
	}
}

func TestComponentAMembershipSendsAtMost120ChunksAMinuteAndEveryAttemptCounts(t *testing.T) {
	s := newAudioSetting(t, meetings.StatusRecording, organizerIn(directory.RoleCollaborator))
	for number := 1; number <= 120; number++ {
		input := s.input([]byte("x"))
		input.Number = number
		if _, err := s.receive(input); err != nil {
			t.Fatalf("chunk %d: %v", number, err)
		}
	}

	_, err := s.receive(s.input([]byte("x")))

	var limited *ratelimit.TooManyError
	if !errors.As(err, &limited) || limited.RetryAfter <= 0 || len(s.chunks.accepted) != 120 {
		t.Fatalf("error %v, accepted %d", err, len(s.chunks.accepted))
	}
}

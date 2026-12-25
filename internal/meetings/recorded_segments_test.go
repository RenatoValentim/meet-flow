package meetings_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func transcribableSetting(t *testing.T) *audioSetting {
	t.Helper()
	s := newAudioSetting(t, meetings.StatusRecorded, fakeActors{})
	stored := s.meeting
	stored.AudioState = meetings.AudioAvailable
	s.store.stored[stored.ID] = stored
	s.meeting = stored
	s.chunks.held = []meetings.HeldChunk{
		{Segment: 2, Number: 1, Offset: 40 * time.Second},
		{Segment: 1, Number: 2, Offset: 5 * time.Second},
		{Segment: 1, Number: 1},
	}
	s.chunks.segment = []meetings.StoredChunk{{Number: 1, MediaType: meetings.MediaTypeWebM, Size: 5}}
	s.audio.saved = map[meetings.ChunkKey][]byte{}
	for segment, audio := range map[int]string{1: "first", 2: "other"} {
		sealed, err := fakeSealer{}.Seal([]byte(audio), s.key(segment, 1).Owner())
		if err != nil {
			t.Fatalf("seal: %v", err)
		}
		s.audio.saved[s.key(segment, 1)] = sealed
	}
	return s
}

func TestComponentRecordedSegmentsAreInOrderWithTheirPlaceInTheRecordingAndTheirAudio(t *testing.T) {
	s := transcribableSetting(t)

	segments, err := s.service.RecordedSegments(context.Background(), organization, s.meeting.ID)

	if err != nil || len(segments) != 2 {
		t.Fatalf("segments %+v (%v)", segments, err)
	}
	for i, want := range []struct {
		number     int
		start, end time.Duration
		audio      string
	}{{1, 0, 10 * time.Second, "first"}, {2, 40 * time.Second, 40*time.Second + time.Millisecond, "other"}} {
		got := segments[i]
		var heard bytes.Buffer
		if err := got.Audio.Stream(context.Background(), &heard); err != nil {
			t.Fatalf("stream: %v", err)
		}
		if got.Number != want.number || got.Place != (meetings.Span{Start: want.start, End: want.end}) || heard.String() != want.audio ||
			got.Audio.MediaType != meetings.MediaTypeWebM {
			t.Errorf("segment %d: %+v holds %q, want %+v", i, got, heard.String(), want)
		}
	}
}

func TestComponentRecordedSegmentsOfAudioThatIsGoneAreRefused(t *testing.T) {
	for state, want := range map[meetings.AudioState]error{
		meetings.AudioExpired: meetings.ErrAudioExpired, meetings.AudioDiscarded: meetings.ErrAudioDiscarded,
	} {
		s := transcribableSetting(t)
		gone := s.meeting
		gone.AudioState = state
		s.store.stored[gone.ID] = gone

		segments, err := s.service.RecordedSegments(context.Background(), organization, gone.ID)

		if len(segments) != 0 || !errors.Is(err, want) || len(s.audio.opened) != 0 {
			t.Errorf("%s: %d segments, error %v", state, len(segments), err)
		}
	}
}

func TestComponentAFailureToReadTheHeldChunksIsReturned(t *testing.T) {
	s := transcribableSetting(t)
	s.chunks.heldErr = errors.New("database down")

	_, err := s.service.RecordedSegments(context.Background(), organization, s.meeting.ID)

	requireError(t, "held chunks", err, s.chunks.heldErr)
}

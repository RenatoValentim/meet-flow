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
	s.chunks.places = []meetings.SegmentPlace{
		{Segment: 1, Place: meetings.Span{End: 7 * time.Second}},
		{Segment: 2, Place: meetings.Span{Start: 40 * time.Second, End: 43 * time.Second}},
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
	}{{1, 0, 7 * time.Second, "first"}, {2, 40 * time.Second, 43 * time.Second, "other"}} {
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

func TestComponentAFailureToReadTheSegmentPlacesIsReturned(t *testing.T) {
	s := transcribableSetting(t)
	s.chunks.placesErr = errors.New("database down")

	_, err := s.service.RecordedSegments(context.Background(), organization, s.meeting.ID)

	requireError(t, "segment places", err, s.chunks.placesErr)
}

package meetings_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func recordedSetting(t *testing.T, actors fakeActors, state meetings.AudioState) *audioSetting {
	t.Helper()
	s := newAudioSetting(t, meetings.StatusRecorded, actors)
	s.meeting.AudioState = state
	s.store.stored[s.meeting.ID] = s.meeting
	return s
}

func (s *audioSetting) keep(segment, number int, audio string) {
	s.t.Helper()
	key := s.key(segment, number)
	sealed, err := fakeSealer{}.Seal([]byte(audio), key.Owner())
	if err != nil {
		s.t.Fatalf("seal: %v", err)
	}
	if s.audio.saved == nil {
		s.audio.saved = map[meetings.ChunkKey][]byte{}
	}
	s.audio.saved[key] = sealed
}

func (s *audioSetting) listen(segment int) (meetings.SegmentAudio, error) {
	s.t.Helper()
	return s.service.ListenToSegment(context.Background(), actingMember(), organization, string(s.meeting.ID), segment)
}

func TestComponentAReaderListensToASegmentAsItsChunksJoinedInOrderWithItsFormat(t *testing.T) {
	s := recordedSetting(t, collaborator(), meetings.AudioAvailable)
	s.keep(2, 1, "one-")
	s.keep(2, 2, "two-")
	s.keep(2, 3, "three")
	s.keep(1, 1, "other segment")
	s.chunks.segment = []meetings.StoredChunk{
		{Number: 1, MediaType: "audio/webm", Size: 4}, {Number: 2, MediaType: "audio/webm", Size: 4}, {Number: 3, MediaType: "audio/webm", Size: 5},
	}

	audio, err := s.listen(2)

	var joined bytes.Buffer
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	if err := audio.Stream(context.Background(), &joined); err != nil {
		t.Fatalf("stream: %v", err)
	}
	if joined.String() != "one-two-three" || audio.MediaType != "audio/webm" || audio.Size != 13 {
		t.Fatalf("heard %q as %s with size %d", joined.String(), audio.MediaType, audio.Size)
	}
}

func TestComponentASegmentIsStreamedOneChunkAtATimeSoItNeverSitsInMemoryWhole(t *testing.T) {
	s := recordedSetting(t, collaborator(), meetings.AudioAvailable)
	s.keep(1, 1, "a")
	s.keep(1, 2, "b")
	s.keep(1, 3, "c")
	s.chunks.segment = []meetings.StoredChunk{
		{Number: 1, MediaType: "audio/webm", Size: 1}, {Number: 2, MediaType: "audio/webm", Size: 1}, {Number: 3, MediaType: "audio/webm", Size: 1},
	}
	audio, err := s.listen(1)
	if err != nil || len(s.audio.opened) != 0 {
		t.Fatalf("listen: %v, chunks opened before streaming %d", err, len(s.audio.opened))
	}

	streamErr := audio.Stream(context.Background(), &failingWriter{after: 1})

	if streamErr == nil || len(s.audio.opened) != 2 {
		t.Fatalf("stream error %v, chunks opened %d, want 2", streamErr, len(s.audio.opened))
	}
}

type failingWriter struct {
	after   int
	written int
}

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.written >= w.after {
		return 0, errors.New("client went away")
	}
	w.written++
	return len(p), nil
}

func TestComponentAChunkThatCannotBeOpenedStopsTheStreamWithAnError(t *testing.T) {
	s := recordedSetting(t, collaborator(), meetings.AudioAvailable)
	s.keep(1, 1, "a")
	s.audio.saved[s.key(1, 1)] = []byte("swapped for another chunk's file")
	s.chunks.segment = []meetings.StoredChunk{{Number: 1, MediaType: "audio/webm", Size: 1}}
	audio, err := s.listen(1)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	var heard bytes.Buffer
	streamErr := audio.Stream(context.Background(), &heard)

	if streamErr == nil || heard.Len() != 0 {
		t.Fatalf("stream error %v, heard %q", streamErr, heard.String())
	}
}

func TestComponentExpiredOrDiscardedAudioIsAnsweredWithItsStateAndNoBytes(t *testing.T) {
	cases := map[meetings.AudioState]error{
		meetings.AudioExpired: meetings.ErrAudioExpired, meetings.AudioDiscarded: meetings.ErrAudioDiscarded,
	}
	for state, want := range cases {
		s := recordedSetting(t, collaborator(), state)
		s.keep(1, 1, "still on disk")
		s.chunks.segment = []meetings.StoredChunk{{Number: 1, MediaType: "audio/webm", Size: 13}}

		audio, err := s.listen(1)

		requireError(t, string(state), err, want)
		if audio.Size != 0 || len(s.audio.opened) != 0 {
			t.Errorf("%s: answered with %+v, opened %d chunks", state, audio, len(s.audio.opened))
		}
	}
}

func TestComponentAMeetingThatIsNotRecordedYetHasNoAudioToHearAndTheAnswerNamesItsState(t *testing.T) {
	for _, status := range []meetings.Status{meetings.StatusScheduled, meetings.StatusRecording, meetings.StatusPaused, meetings.StatusUploading, meetings.StatusCancelled} {
		s := newAudioSetting(t, status, collaborator())

		_, err := s.listen(1)

		var refusal meetings.StateRefusal
		if !errors.Is(err, meetings.ErrMeetingNotRecorded) || !errors.As(err, &refusal) || refusal.Current != status {
			t.Errorf("%s: error %v", status, err)
		}
	}
}

func TestComponentASegmentTheRecordingDoesNotHoldIsNotFound(t *testing.T) {
	s := recordedSetting(t, collaborator(), meetings.AudioAvailable)
	s.chunks.segment = nil

	_, err := s.listen(7)

	requireError(t, "segment", err, meetings.ErrSegmentNotFound)
}

func TestComponentWhoeverMayNotReadTheMeetingGetsTheAnswerForAMeetingThatDoesNotExist(t *testing.T) {
	elsewhere := fakeActors{actor: meetings.Actor{Membership: "x",
		Departments: map[organizations.DepartmentID]directory.Role{"other": directory.RoleDepartmentManager}}}
	s := recordedSetting(t, elsewhere, meetings.AudioAvailable)
	s.chunks.segment = []meetings.StoredChunk{{Number: 1, MediaType: "audio/webm", Size: 1}}
	s.keep(1, 1, "x")
	missing := recordedSetting(t, collaborator(), meetings.AudioAvailable)

	_, hidden := s.listen(1)
	_, absent := missing.service.ListenToSegment(context.Background(), actingMember(), organization, "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c", 1)
	_, malformed := missing.service.ListenToSegment(context.Background(), actingMember(), organization, "../etc/passwd", 1)

	for name, err := range map[string]error{"hidden": hidden, "absent": absent, "malformed": malformed} {
		requireError(t, name, err, meetings.ErrMeetingNotFound)
	}
	if len(s.audio.opened) != 0 {
		t.Fatalf("opened %d chunks for someone who may not read", len(s.audio.opened))
	}
}

func TestComponentListeningChecksTheOrganizationOfTheCaller(t *testing.T) {
	s := recordedSetting(t, collaborator(), meetings.AudioAvailable)

	_, err := s.service.ListenToSegment(context.Background(), actingMember(), "another-organization", string(s.meeting.ID), 1)

	requireError(t, "organization", err, organizations.ErrNotFound)
}

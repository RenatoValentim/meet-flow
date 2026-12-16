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
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
)

func TestComponentTheRecordingDeviceSendsAChunkThatIsSealedForItsIdentityAndStoredOnce(t *testing.T) {
	s := newAudioSetting(t, meetings.StatusRecording, organizerIn(directory.RoleCollaborator))
	audio := []byte("opus bytes")
	input := s.input(audio)
	input.Segment, input.Number, input.Offset = 2, 9, 41*time.Second

	received, err := s.receive(input)

	key := s.key(2, 9)
	want := append([]byte("sealed:"+string(key.Owner())+"|"), audio...)
	if err != nil || received.Duplicate || received.Key != key || received.Offset != 41*time.Second || received.Size != len(audio) ||
		received.Checksum != input.Checksum || !bytes.Equal(s.audio.saved[key], want) {
		t.Fatalf("received %+v, error %v, saved %q", received, err, s.audio.saved[key])
	}
	got := s.chunks.accepted
	sum := sha256.Sum256(audio)
	if len(got) != 1 || got[0].Key != key || got[0].Checksum != sum || got[0].Size != len(audio) || got[0].MediaType != "audio/webm" ||
		got[0].Offset != 41*time.Second || !got[0].ReceivedAt.Equal(now()) || got[0].ID == "" {
		t.Fatalf("accepted %+v", got)
	}
}

func TestComponentAChunkIsAcceptedWhileThePausedMeetingWaitsForLateOnes(t *testing.T) {
	s := newAudioSetting(t, meetings.StatusPaused, organizerIn(directory.RoleCollaborator))

	_, err := s.receive(s.input([]byte("late")))

	if err != nil || len(s.chunks.accepted) != 1 {
		t.Fatalf("error %v, accepted %d", err, len(s.chunks.accepted))
	}
}

func TestComponentTheSameBytesSentAgainSucceedAndStoreNothingAndOtherBytesAreRefused(t *testing.T) {
	s := newAudioSetting(t, meetings.StatusRecording, organizerIn(directory.RoleCollaborator))
	if _, err := s.receive(s.input([]byte("first"))); err != nil {
		t.Fatalf("first: %v", err)
	}
	s.chunks.existing = map[meetings.ChunkKey]meetings.NewChunk{s.key(1, 1): s.chunks.accepted[0]}
	s.audio.saved = nil

	again, againErr := s.receive(s.input([]byte("first")))
	_, otherErr := s.receive(s.input([]byte("other")))
	moved := s.input([]byte("first"))
	moved.Offset += time.Second
	_, movedErr := s.receive(moved)

	if againErr != nil || !again.Duplicate || len(s.audio.saved) != 0 || len(s.chunks.accepted) != 1 {
		t.Fatalf("again %+v, error %v, saved %d", again, againErr, len(s.audio.saved))
	}
	requireError(t, "other bytes", otherErr, meetings.ErrChunkConflict)
	requireError(t, "other position", movedErr, meetings.ErrChunkConflict)
}

func TestComponentOnlyTheDeviceThatStartedTheRecordingSendsChunks(t *testing.T) {
	cases := map[string]string{"another device": "a-different-secret", "no secret": ""}
	for name, secret := range cases {
		s := newAudioSetting(t, meetings.StatusRecording, organizerIn(directory.RoleCollaborator))
		input := s.input([]byte("x"))
		input.DeviceSecret = secret

		_, err := s.receive(input)

		requireError(t, name, err, meetings.ErrNotRecordingDevice)
		if len(s.audio.saved) != 0 || len(s.chunks.accepted) != 0 {
			t.Errorf("%s: a refused chunk was stored", name)
		}
	}
	s := newAudioSetting(t, meetings.StatusRecording, organizerIn(directory.RoleCollaborator))
	s.chunks.deviceErr = meetings.ErrNotRecordingDevice
	_, err := s.receive(s.input([]byte("x")))
	requireError(t, "meeting without a device", err, meetings.ErrNotRecordingDevice)
}

func TestComponentChunksAreRefusedUnlessTheMeetingIsRecordingOrPausedAndTheRefusalNamesTheState(t *testing.T) {
	for _, status := range []meetings.Status{meetings.StatusScheduled, meetings.StatusCancelled} {
		s := newAudioSetting(t, status, organizerIn(directory.RoleCollaborator))

		_, err := s.receive(s.input([]byte("x")))

		var refusal meetings.StateRefusal
		if !errors.Is(err, meetings.ErrMeetingNotAcceptingAudio) || !errors.As(err, &refusal) || refusal.Current != status {
			t.Errorf("%s: error %v", status, err)
		}
	}
}

func TestComponentOnlyThePlacedOrganizerSendsChunksAndOthersDoNotLearnTheMeetingExists(t *testing.T) {
	cases := map[string]struct {
		actors fakeActors
		want   error
	}{
		"another manager":    {manager(), meetings.ErrSendAudioDenied},
		"a stranger":         {fakeActors{actor: meetings.Actor{Membership: "x"}}, meetings.ErrMeetingNotFound},
		"without assignment": {organizerIn(""), meetings.ErrSendAudioDenied},
	}
	for name, c := range cases {
		s := newAudioSetting(t, meetings.StatusRecording, c.actors)

		_, err := s.receive(s.input([]byte("x")))

		requireError(t, name, err, c.want)
		if len(s.chunks.accepted) != 0 {
			t.Errorf("%s: stored a chunk", name)
		}
	}
}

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

func TestComponentTheStoresFailuresReachTheCallerAndAFailedSaveStoresNothing(t *testing.T) {
	down := errors.New("disk down")
	s := newAudioSetting(t, meetings.StatusRecording, organizerIn(directory.RoleCollaborator))
	s.audio.err = down
	_, saveErr := s.receive(s.input([]byte("x")))
	s.audio.err = nil
	s.chunks.failure = down
	_, storeErr := s.receive(s.input([]byte("x")))
	s.chunks.failure = nil
	s.service.Sealer = fakeSealer{err: down}
	_, sealErr := s.receive(s.input([]byte("x")))

	requireError(t, "save", saveErr, down)
	requireError(t, "store", storeErr, down)
	requireError(t, "seal", sealErr, down)
	if len(s.chunks.accepted) != 0 {
		t.Fatalf("accepted %d chunks", len(s.chunks.accepted))
	}
}

func TestComponentTheChunkChecksTheOrganizationAndReadErrors(t *testing.T) {
	s := newAudioSetting(t, meetings.StatusRecording, organizerIn(directory.RoleCollaborator))
	_, noOrganization := s.service.ReceiveChunk(t.Context(), organizations.Member{User: actingMember().User}, organization,
		string(s.meeting.ID), s.input([]byte("x")))
	_, missing := s.service.ReceiveChunk(t.Context(), actingMember(), organization, "../x", s.input([]byte("x")))

	requireError(t, "no organization", noOrganization, organizations.ErrActiveOrganizationRequired)
	requireError(t, "missing meeting", missing, meetings.ErrMeetingNotFound)
}

func TestComponentThePolicyLetsOnlyThePlacedOrganizerSendAudio(t *testing.T) {
	organizer := meetings.Actor{Membership: "o", Departments: map[organizations.DepartmentID]directory.Role{department: directory.RoleCollaborator}}
	manager := meetings.Actor{Membership: "m", Departments: map[organizations.DepartmentID]directory.Role{department: directory.RoleDepartmentManager}}
	request := meetings.AccessRequest{Action: meetings.ActionSendAudio, Department: department, Organizer: "o"}

	if !meetings.Allows(organizer, request) || meetings.Allows(manager, request) {
		t.Fatalf("organizer %v, manager %v", meetings.Allows(organizer, request), meetings.Allows(manager, request))
	}
}

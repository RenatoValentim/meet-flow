package meetings_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
)

type fakeChunks struct {
	device    meetings.DeviceSecretHash
	deviceErr error
	accepted  []meetings.NewChunk
	existing  map[meetings.ChunkKey]meetings.NewChunk
	failure   error
	segment   []meetings.StoredChunk
	places    []meetings.SegmentPlace
	placesErr error
}

func (f *fakeChunks) SegmentPlaces(context.Context, organizations.ID, meetings.MeetingID) ([]meetings.SegmentPlace, error) {
	return f.places, f.placesErr
}

func (f *fakeChunks) SegmentChunks(context.Context, organizations.ID, meetings.MeetingID, int) ([]meetings.StoredChunk, error) {
	return f.segment, nil
}

func (f *fakeChunks) DeviceSecretHash(context.Context, organizations.ID, meetings.MeetingID) (meetings.DeviceSecretHash, error) {
	return f.device, f.deviceErr
}

func (f *fakeChunks) AcceptChunk(ctx context.Context, chunk meetings.NewChunk, save func(context.Context) error) (bool, error) {
	if f.failure != nil {
		return false, f.failure
	}
	if earlier, found := f.existing[chunk.Key]; found {
		if earlier.Checksum != chunk.Checksum || earlier.Offset != chunk.Offset {
			return false, meetings.ErrChunkConflict
		}
		return true, nil
	}
	if err := save(ctx); err != nil {
		return false, err
	}
	f.accepted = append(f.accepted, chunk)
	return false, nil
}

type fakeAudio struct {
	saved     map[meetings.ChunkKey][]byte
	err       error
	opened    []meetings.ChunkKey
	deleted   []meetings.MeetingID
	deleteErr error
}

func (f *fakeAudio) OpenChunk(_ context.Context, key meetings.ChunkKey) ([]byte, error) {
	f.opened = append(f.opened, key)
	if f.err != nil {
		return nil, f.err
	}
	return f.saved[key], nil
}

func (f *fakeAudio) DeleteMeeting(_ context.Context, _ organizations.ID, meeting meetings.MeetingID) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deleted = append(f.deleted, meeting)
	return nil
}

func (f *fakeAudio) SaveChunk(_ context.Context, key meetings.ChunkKey, sealed []byte) error {
	if f.err != nil {
		return f.err
	}
	if f.saved == nil {
		f.saved = map[meetings.ChunkKey][]byte{}
	}
	f.saved[key] = sealed
	return nil
}

type fakeSealer struct{ err error }

func (f fakeSealer) Seal(plaintext, owner []byte) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	return append(append(append([]byte("sealed:"), owner...), '|'), plaintext...), nil
}

func (f fakeSealer) Open(sealed, owner []byte) ([]byte, error) {
	prefix := append(append([]byte("sealed:"), owner...), '|')
	if f.err != nil || !bytes.HasPrefix(sealed, prefix) {
		return nil, errors.New("cannot open")
	}
	return bytes.TrimPrefix(sealed, prefix), nil
}

type fakeLimits struct {
	events map[string][]time.Time
}

func (f *fakeLimits) Recent(_ context.Context, scope ratelimit.Scope, subject string, since time.Time) (ratelimit.Window, error) {
	var window ratelimit.Window
	for _, at := range f.events[string(scope)+"/"+subject] {
		if at.After(since) {
			window.Count++
			if window.Oldest.IsZero() || at.Before(window.Oldest) {
				window.Oldest = at
			}
		}
	}
	return window, nil
}

func (f *fakeLimits) Record(_ context.Context, scope ratelimit.Scope, subject string, at time.Time) error {
	if f.events == nil {
		f.events = map[string][]time.Time{}
	}
	f.events[string(scope)+"/"+subject] = append(f.events[string(scope)+"/"+subject], at)
	return nil
}

type audioSetting struct {
	t       *testing.T
	service *meetings.Service
	store   *fakeStore
	chunks  *fakeChunks
	audio   *fakeAudio
	limits  *fakeLimits
	meeting meetings.Meeting
	secret  string
}

const deviceSecret = "the-device-secret"

func newAudioSetting(t *testing.T, status meetings.Status, actors fakeActors) *audioSetting {
	t.Helper()
	store, stored := storedMeeting("organizer")
	stored.Status = status
	store.stored[stored.ID] = stored
	s := &audioSetting{
		t: t, store: store, meeting: stored, secret: deviceSecret, audio: &fakeAudio{}, limits: &fakeLimits{},
		chunks: &fakeChunks{device: meetings.HashDeviceSecret(deviceSecret)},
	}
	s.service = meetings.NewService(meetings.Dependencies{
		Clock: fakeClock{}, Randomness: rand.Reader, Actors: actors, Store: store, Roster: store, Recording: store,
		Chunks: s.chunks, Audio: s.audio, Sealer: fakeSealer{}, Limits: s.limits,
	})
	return s
}

func (s *audioSetting) input(audio []byte) meetings.ChunkInput {
	sum := sha256.Sum256(audio)
	return meetings.ChunkInput{
		Segment: 1, Number: 1, Offset: 5 * time.Second, MediaType: "audio/webm", Checksum: hex.EncodeToString(sum[:]),
		DeviceSecret: s.secret, Audio: bytes.NewReader(audio),
	}
}

func (s *audioSetting) receive(input meetings.ChunkInput) (meetings.ReceivedChunk, error) {
	s.t.Helper()
	return s.service.ReceiveChunk(context.Background(), actingMember(), organization, string(s.meeting.ID), input)
}

func (s *audioSetting) key(segment, number int) meetings.ChunkKey {
	return meetings.ChunkKey{Organization: organization, Meeting: s.meeting.ID, Segment: segment, Number: number}
}

func requireError(t *testing.T, name string, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Errorf("%s: error %v, want %v", name, got, want)
	}
}

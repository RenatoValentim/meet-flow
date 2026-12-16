package postgres_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func (s participantSetting) startRecordingWithDevice(ctx context.Context, t *testing.T, secret string) {
	t.Helper()
	notice := publishOrganization(ctx, t, s.store, s.first, "Own")
	start := s.recording(notice.ID)
	start.DeviceSecretHash = meetings.HashDeviceSecret(secret)
	if _, err := s.store.StartRecording(ctx, start); err != nil {
		t.Fatalf("start: %v", err)
	}
}

func (s participantSetting) chunk(segment, number int, audio string) meetings.NewChunk {
	return meetings.NewChunk{
		ID: uuid.NewString(), Key: meetings.ChunkKey{Organization: s.meeting.Organization, Meeting: s.meeting.ID, Segment: segment, Number: number},
		Offset: 12 * time.Second, MediaType: meetings.MediaTypeWebM, Size: len(audio), Checksum: sha256.Sum256([]byte(audio)), ReceivedAt: storeNow(),
	}
}

func (s participantSetting) chunkRows(ctx context.Context, t *testing.T) int {
	t.Helper()
	var count int
	if err := s.database.owner.QueryRow(ctx, `SELECT count(*) FROM audio_chunks`).Scan(&count); err != nil {
		t.Fatalf("count chunks: %v", err)
	}
	return count
}

func TestIntegrationTheStoreKeepsTheHashOfTheDeviceThatStartedAndOnlyForItsOwnOrganization(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	_, before := s.store.DeviceSecretHash(ctx, s.meeting.Organization, s.meeting.ID)
	s.startRecordingWithDevice(ctx, t, "secret")

	got, err := s.store.DeviceSecretHash(ctx, s.meeting.Organization, s.meeting.ID)
	_, elsewhere := s.store.DeviceSecretHash(ctx, organizations.ID(s.second.organization), s.meeting.ID)

	if !errors.Is(before, meetings.ErrNotRecordingDevice) || err != nil || got != meetings.HashDeviceSecret("secret") ||
		!errors.Is(elsewhere, meetings.ErrNotRecordingDevice) {
		t.Fatalf("before %v, got %x (%v), elsewhere %v", before, got, err, elsewhere)
	}
}

func TestIntegrationAChunkIsKeptOnceAndSavedInsideItsTransaction(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "secret")
	saves := 0
	save := func(context.Context) error { saves++; return nil }

	first, firstErr := s.store.AcceptChunk(ctx, s.chunk(1, 1, "audio"), save)
	again, againErr := s.store.AcceptChunk(ctx, s.chunk(1, 1, "audio"), save)
	_, otherBytes := s.store.AcceptChunk(ctx, s.chunk(1, 1, "other"), save)
	moved := s.chunk(1, 1, "audio")
	moved.Offset += time.Second
	_, otherPosition := s.store.AcceptChunk(ctx, moved, save)
	_, next := s.store.AcceptChunk(ctx, s.chunk(1, 2, "audio"), save)
	_, nextSegment := s.store.AcceptChunk(ctx, s.chunk(2, 1, "audio"), save)

	if first || firstErr != nil || !again || againErr != nil || next != nil || nextSegment != nil {
		t.Fatalf("first %v (%v), again %v (%v), next %v, next segment %v", first, firstErr, again, againErr, next, nextSegment)
	}
	if !errors.Is(otherBytes, meetings.ErrChunkConflict) || !errors.Is(otherPosition, meetings.ErrChunkConflict) {
		t.Fatalf("other bytes %v, other position %v", otherBytes, otherPosition)
	}
	if saves != 3 || s.chunkRows(ctx, t) != 3 {
		t.Fatalf("saves %d, rows %d", saves, s.chunkRows(ctx, t))
	}
}

func TestIntegrationAChunkWhoseSaveFailsIsNotKeptAndARetryStoresIt(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "secret")
	down := errors.New("disk down")

	_, failed := s.store.AcceptChunk(ctx, s.chunk(1, 1, "audio"), func(context.Context) error { return down })
	rows := s.chunkRows(ctx, t)
	duplicate, retried := s.store.AcceptChunk(ctx, s.chunk(1, 1, "audio"), func(context.Context) error { return nil })

	if !errors.Is(failed, down) || rows != 0 || duplicate || retried != nil || s.chunkRows(ctx, t) != 1 {
		t.Fatalf("failed %v, rows %d, duplicate %v, retried %v", failed, rows, duplicate, retried)
	}
}

func TestIntegrationAChunkForAMeetingTheOrganizationDoesNotHaveIsRefusedWithoutSaving(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "secret")
	foreign := s.chunk(1, 1, "audio")
	foreign.Key.Organization = organizations.ID(s.second.organization)
	saved := false

	_, err := s.store.AcceptChunk(ctx, foreign, func(context.Context) error { saved = true; return nil })

	if !errors.Is(err, meetings.ErrMeetingNotFound) || saved || s.chunkRows(ctx, t) != 0 {
		t.Fatalf("error %v, saved %v, rows %d", err, saved, s.chunkRows(ctx, t))
	}
}

func TestIntegrationChunksSentTogetherUnderOneIdentityKeepExactlyOne(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "secret")
	var saves, conflicts, duplicates atomic.Int32
	var wait sync.WaitGroup

	for i := range 8 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			audio := "variant " + string(rune('a'+i%2))
			duplicate, err := s.store.AcceptChunk(ctx, s.chunk(1, 1, audio), func(context.Context) error { saves.Add(1); return nil })
			switch {
			case errors.Is(err, meetings.ErrChunkConflict):
				conflicts.Add(1)
			case err == nil && duplicate:
				duplicates.Add(1)
			case err != nil:
				t.Errorf("accept: %v", err)
			}
		}()
	}
	wait.Wait()

	if saves.Load() != 1 || s.chunkRows(ctx, t) != 1 || conflicts.Load()+duplicates.Load() != 7 {
		t.Fatalf("saves %d, rows %d, conflicts %d, duplicates %d", saves.Load(), s.chunkRows(ctx, t), conflicts.Load(), duplicates.Load())
	}
}

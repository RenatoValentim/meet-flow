package postgres_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

func TestIntegrationWaitingTranscriptsReachEveryOrganizationOldestFirstAndSkipTheOnesAJobHolds(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	now := storeNow()
	newer := s.seedTranscript(ctx, t, s.first, "in_progress", now)
	older := s.seedTranscript(ctx, t, s.second, "in_progress", now.Add(-time.Hour))
	held := s.seedTranscript(ctx, t, s.first, "in_progress", now.Add(-2*time.Hour))
	s.seedTranscript(ctx, t, s.first, "ready", now)
	s.seedTranscript(ctx, t, s.first, "failed", now)
	s.claim(ctx, t, claimOf(s.first, held, now))

	waiting, err := s.store.WaitingTranscripts(ctx, now.Add(time.Hour-time.Second))
	again, againErr := s.store.WaitingTranscripts(ctx, now.Add(time.Hour))

	want := []transcripts.Waiting{claimOf(s.second, older, now).Waiting, claimOf(s.first, newer, now).Waiting}
	if err != nil || !reflect.DeepEqual(waiting, want) {
		t.Errorf("waiting %+v (%v), want %+v", waiting, err, want)
	}
	if againErr != nil || len(again) != 3 {
		t.Errorf("%d waiting once the abandoned job's time is over (%v), want 3", len(again), againErr)
	}
}

func TestIntegrationOnlyOneJobHoldsATranscriptUntilItsTimeIsOver(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	now := storeNow()
	id := s.seedTranscript(ctx, t, s.first, "in_progress", now)
	other := s.seedTranscript(ctx, t, s.first, "in_progress", now)
	first := claimOf(s.first, id, now)

	claimed := s.claim(ctx, t, first)
	tooSoon := s.claim(ctx, t, claimOf(s.first, id, now.Add(time.Hour-time.Second)))
	untouched := s.claim(ctx, t, claimOf(s.first, other, now))
	second := claimOf(s.first, id, now.Add(time.Hour))
	afterwards := s.claim(ctx, t, second)
	late := s.complete(ctx, t, completionOf(first))
	if err := s.store.FailTranscript(ctx, first); err != nil {
		t.Fatalf("fail: %v", err)
	}
	if err := s.store.ReleaseTranscript(ctx, first); err != nil {
		t.Fatalf("release: %v", err)
	}
	stillHeld := !s.claim(ctx, t, claimOf(s.first, id, now.Add(time.Hour)))

	if !claimed || tooSoon || !untouched || !afterwards {
		t.Errorf("claimed %v, too soon %v, other meeting %v, afterwards %v", claimed, tooSoon, untouched, afterwards)
	}
	if late || !stillHeld || s.transcript(ctx, t, s.first, id).Status != transcripts.StatusInProgress || !s.complete(ctx, t, completionOf(second)) {
		t.Errorf("the abandoned job changed the Transcript: stored %v, still held %v", late, stillHeld)
	}
}

func TestIntegrationAReleasedTranscriptIsTakenAtOnceAndAFailedOneNeverAgain(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	now := storeNow()
	id := s.seedTranscript(ctx, t, s.first, "in_progress", now)
	neighbour := s.seedTranscript(ctx, t, s.first, "in_progress", now)
	first := claimOf(s.first, id, now)
	s.claim(ctx, t, first)

	if err := s.store.ReleaseTranscript(ctx, first); err != nil {
		t.Fatalf("release: %v", err)
	}
	second := claimOf(s.first, id, now)
	retaken := s.claim(ctx, t, second)
	if err := s.store.FailTranscript(ctx, second); err != nil {
		t.Fatalf("fail: %v", err)
	}

	if !retaken || s.transcript(ctx, t, s.first, id).Status != transcripts.StatusFailed || s.claim(ctx, t, claimOf(s.first, id, now.Add(2*time.Hour))) {
		t.Errorf("retaken %v, transcript %+v", retaken, s.transcript(ctx, t, s.first, id))
	}
	if s.complete(ctx, t, completionOf(second)) || s.transcript(ctx, t, s.first, neighbour).Status != transcripts.StatusInProgress {
		t.Error("a failed job stored a result, or another meeting's Transcript changed")
	}
}

func TestIntegrationACompletedTranscriptIsStoredOnceWithItsTurnsInOrderAndOneAuditRecord(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id := s.seedTranscript(ctx, t, s.first, "in_progress", storeNow())
	neighbour := s.seedTranscript(ctx, t, s.first, "in_progress", storeNow())
	claim := claimOf(s.first, id, storeNow())
	s.claim(ctx, t, claim)
	completion := completionOf(claim)

	stored := s.complete(ctx, t, completion)
	again := s.complete(ctx, t, completionOf(claim))
	if err := s.store.FailTranscript(ctx, claim); err != nil {
		t.Fatalf("fail: %v", err)
	}

	found := s.transcript(ctx, t, s.first, id)
	want := transcripts.StoredTranscript{Status: transcripts.StatusReady, VoicesNeedChecking: true, Turns: completion.Turns, RetriedAt: []time.Time{}, VoiceNames: []transcripts.SealedVoiceName{}, LastTurn: 2, LastVoice: 2}
	if !stored || again || !reflect.DeepEqual(found, want) || s.transcriptRecords(ctx, t, id) != 1 {
		t.Errorf("stored %v, again %v, %d records, found %+v, want %+v", stored, again, s.transcriptRecords(ctx, t, id), found, want)
	}
	if other := s.transcript(ctx, t, s.first, neighbour); other.Status != transcripts.StatusInProgress || len(other.Turns) != 0 {
		t.Errorf("another meeting's Transcript is %+v", other)
	}
	if s.claim(ctx, t, claimOf(s.first, id, storeNow().Add(2*time.Hour))) {
		t.Error("a ready Transcript was taken by another job")
	}
}

func TestIntegrationAResultIsRefusedOnceTheAudioIsGone(t *testing.T) {
	for _, state := range []string{"discarded", "expired"} {
		ctx := context.Background()
		s := newExpirySetting(ctx, t)
		id := s.seedTranscript(ctx, t, s.first, "in_progress", storeNow())
		s.seedRecorded(ctx, t, s.first, "available", storeNow())
		claim := claimOf(s.first, id, storeNow())
		s.claim(ctx, t, claim)
		tag, err := s.database.owner.Exec(ctx, makeRecorded, id, state, storeNow())
		requireExec(t, tag, err)

		if s.complete(ctx, t, completionOf(claim)) || len(s.transcript(ctx, t, s.first, id).Turns) != 0 || s.transcriptRecords(ctx, t, id) != 0 {
			t.Errorf("%s: a late result was stored", state)
		}
	}
}

func TestIntegrationAJobNamingTheWrongOrganizationChangesNothing(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id := s.seedTranscript(ctx, t, s.first, "in_progress", storeNow())
	claim := claimOf(s.first, id, storeNow())
	s.claim(ctx, t, claim)
	crossed := completionOf(claim)
	crossed.Claim.Organization = organizations.ID(s.second.organization)

	stored := s.complete(ctx, t, crossed)

	if stored || s.claim(ctx, t, claimOf(s.second, id, storeNow().Add(2*time.Hour))) || s.transcript(ctx, t, s.first, id).Status != transcripts.StatusInProgress {
		t.Error("another Organization changed the Transcript")
	}
	if seen := s.transcript(ctx, t, s.second, id); seen.Status != transcripts.StatusUnavailable {
		t.Errorf("another Organization sees %+v", seen)
	}
	if missing := s.transcript(ctx, t, s.first, uuid.NewString()); missing.Status != transcripts.StatusUnavailable {
		t.Errorf("a meeting with no Transcript shows %+v", missing)
	}
}

func TestIntegrationATranscriptIsRequestedOnceWhenTheRecordingIsCompleteAndOnlyWhenAsked(t *testing.T) {
	for _, wanted := range []bool{true, false} {
		ctx := context.Background()
		s := newParticipantSetting(ctx, t)
		s.startRecordingWithDevice(ctx, t, "secret")
		finish := meetings.NewFinish{
			Organization: s.meeting.Organization, Meeting: s.meeting.ID, At: storeNow().Add(time.Minute), Transcribe: wanted,
			Segments: []meetings.SegmentDeclaration{{Segment: 1, Chunks: 1, End: 20 * time.Second}},
			Record:   meetingRecordFor(s.first, s.meeting, "recording_finished"),
		}
		if _, err := s.store.FinishRecording(ctx, finish); err != nil {
			t.Fatalf("finish: %v", err)
		}
		uploading, err := s.store.FindTranscript(ctx, s.meeting.Organization, s.meeting.ID)
		if err != nil || uploading.Status != transcripts.StatusUnavailable {
			t.Fatalf("requested before the audio arrived: %+v (%v)", uploading, err)
		}
		chunk := s.chunk(1, 1, "a")
		chunk.Transcribe = wanted
		for range 2 {
			if _, err := s.store.AcceptChunk(ctx, chunk, func(context.Context) error { return nil }); err != nil {
				t.Fatalf("accept: %v", err)
			}
		}

		found, err := s.store.FindTranscript(ctx, s.meeting.Organization, s.meeting.ID)

		want := transcripts.StatusUnavailable
		if wanted {
			want = transcripts.StatusInProgress
		}
		if err != nil || found.Status != want {
			t.Errorf("wanted %v: %+v (%v)", wanted, found, err)
		}
	}
}

func TestIntegrationDiscardingTheAudioDeletesATranscriptThatIsNotReadyAndKeepsAReadyOne(t *testing.T) {
	for status, want := range map[string]transcripts.Status{
		"in_progress": transcripts.StatusUnavailable, "failed": transcripts.StatusUnavailable, "ready": transcripts.StatusReady,
	} {
		ctx := context.Background()
		s := newParticipantSetting(ctx, t)
		s.finishedWithChunks(ctx, t, 1)
		tag, err := s.database.owner.Exec(ctx, seedTranscript, string(s.meeting.ID), string(s.meeting.Organization), status, storeNow())
		requireExec(t, tag, err)

		discard := s.discard()
		if status == "ready" {
			discard.Transcript = meetings.TranscriptKept
		}
		if _, err := s.store.DiscardAudio(ctx, discard, func(context.Context) error { return nil }); err != nil {
			t.Fatalf("discard: %v", err)
		}

		if found, err := s.store.FindTranscript(ctx, s.meeting.Organization, s.meeting.ID); err != nil || found.Status != want {
			t.Errorf("%s: %+v (%v), want %s", status, found, err, want)
		}
	}
}

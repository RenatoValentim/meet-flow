package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const countDiscardAudit = `SELECT count(*) FROM audit_records WHERE meeting_id = $1 AND action = 'audio_discarded'`

func (s participantSetting) discard() meetings.NewDiscard {
	return meetings.NewDiscard{
		Organization: s.meeting.Organization, Meeting: s.meeting.ID, At: storeNow().Add(time.Hour),
		Record: meetingRecordFor(s.first, s.meeting, audit.ActionAudioDiscarded),
	}
}

func (s participantSetting) finishedWithChunks(ctx context.Context, t *testing.T, declared int) {
	t.Helper()
	s.startRecordingWithDevice(ctx, t, "secret")
	if _, err := s.store.AcceptChunk(ctx, s.chunk(1, 1, "a"), func(context.Context) error { return nil }); err != nil {
		t.Fatalf("accept: %v", err)
	}
	finish := meetings.NewFinish{
		Organization: s.meeting.Organization, Meeting: s.meeting.ID, At: storeNow().Add(time.Minute),
		Segments: []meetings.SegmentDeclaration{{Segment: 1, Chunks: declared, End: 20 * time.Second}},
		Record:   meetingRecordFor(s.first, s.meeting, audit.ActionRecordingFinished),
	}
	if _, err := s.store.FinishRecording(ctx, finish); err != nil {
		t.Fatalf("finish: %v", err)
	}
}

func (s participantSetting) discardRecords(ctx context.Context, t *testing.T) int {
	t.Helper()
	var count int
	if err := s.database.owner.QueryRow(ctx, countDiscardAudit, string(s.meeting.ID)).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	return count
}

func TestIntegrationDiscardingDeletesTheFilesBeforeMarkingAndAFailureMarksNothing(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.finishedWithChunks(ctx, t, 1)
	failure := errors.New("disk failure")

	failed, failedErr := s.store.DiscardAudio(ctx, s.discard(), func(context.Context) error { return failure })
	statusAfterFailure := s.status(ctx, t)
	recordsAfterFailure := s.discardRecords(ctx, t)
	var filesGoneBeforeMark bool
	done, err := s.store.DiscardAudio(ctx, s.discard(), func(ctx context.Context) error {
		var state *string
		filesGoneBeforeMark = s.database.owner.QueryRow(ctx, `SELECT audio_state FROM meetings WHERE id = $1`, string(s.meeting.ID)).Scan(&state) == nil
		return nil
	})

	if !errors.Is(failedErr, failure) || failed.ID != "" || statusAfterFailure != meetings.StatusRecorded || recordsAfterFailure != 0 {
		t.Fatalf("failure: %v, %+v, status %s, records %d", failedErr, failed, statusAfterFailure, recordsAfterFailure)
	}
	if err != nil || !filesGoneBeforeMark || done.Status != meetings.StatusRecorded || done.AudioState != meetings.AudioDiscarded || s.discardRecords(ctx, t) != 1 {
		t.Fatalf("discard: %+v (%v), records %d", done, err, s.discardRecords(ctx, t))
	}
}

func TestIntegrationDiscardingAgainCallsNothingAndStoresNothing(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.finishedWithChunks(ctx, t, 1)
	if _, err := s.store.DiscardAudio(ctx, s.discard(), func(context.Context) error { return nil }); err != nil {
		t.Fatalf("discard: %v", err)
	}
	called := false

	again, err := s.store.DiscardAudio(ctx, s.discard(), func(context.Context) error { called = true; return nil })

	if err != nil || called || again.AudioState != meetings.AudioDiscarded || s.discardRecords(ctx, t) != 1 {
		t.Fatalf("again %+v (%v), called %v, records %d", again, err, called, s.discardRecords(ctx, t))
	}
}

func TestIntegrationDiscardingAnUploadingMeetingRecordsItAndNoChunkIsKeptAfterwards(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.finishedWithChunks(ctx, t, 3)

	done, err := s.store.DiscardAudio(ctx, s.discard(), func(context.Context) error { return nil })
	missing := s.store.AcceptChunk
	_, missingErr := missing(ctx, s.chunk(1, 2, "b"), func(context.Context) error { return nil })
	_, sameErr := missing(ctx, s.chunk(1, 1, "a"), func(context.Context) error { return nil })

	if err != nil || done.Status != meetings.StatusRecorded || done.AudioState != meetings.AudioDiscarded {
		t.Fatalf("discard: %+v (%v)", done, err)
	}
	if !errors.Is(missingErr, meetings.ErrChunkNotExpected) || !errors.Is(sameErr, meetings.ErrChunkNotExpected) || s.chunkRows(ctx, t) != 1 {
		t.Fatalf("missing %v, same %v, rows %d", missingErr, sameErr, s.chunkRows(ctx, t))
	}
}

func TestIntegrationDiscardingIsRefusedBeforeTheRecordingIsFinishedAndAcrossOrganizations(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "secret")
	called := false
	deleteFiles := func(context.Context) error { called = true; return nil }

	_, recording := s.store.DiscardAudio(ctx, s.discard(), deleteFiles)
	elsewhere := s.discard()
	elsewhere.Organization = organizations.ID(s.second.organization)
	_, crossed := s.store.DiscardAudio(ctx, elsewhere, deleteFiles)

	var refusal meetings.StateRefusal
	if !errors.Is(recording, meetings.ErrAudioNotDiscardable) || !errors.As(recording, &refusal) || refusal.Current != meetings.StatusRecording ||
		!errors.Is(crossed, meetings.ErrMeetingNotFound) || called || s.discardRecords(ctx, t) != 0 {
		t.Fatalf("recording %v, crossed %v, called %v", recording, crossed, called)
	}
}

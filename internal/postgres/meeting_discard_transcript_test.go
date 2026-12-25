package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const countDependents = `SELECT (SELECT count(*) FROM transcripts WHERE meeting_id = $1) + (SELECT count(*) FROM transcript_turns WHERE meeting_id = $1)
	+ (SELECT count(*) FROM transcript_corrections WHERE meeting_id = $1) + (SELECT count(*) FROM transcript_voice_names WHERE meeting_id = $1)`

func (s expirySetting) corrected(ctx context.Context, t *testing.T) string {
	t.Helper()
	id := s.completed(ctx, t, s.first)
	s.changeVoiceName(ctx, t, s.first, id, 1, "ana")
	if err := s.correct(ctx, s.first, id, 1, 1, "corrected"); err != nil {
		t.Fatalf("correct: %v", err)
	}
	return id
}

func (s expirySetting) discardWith(ctx context.Context, meeting string, choice meetings.TranscriptChoice, deleteFiles func(context.Context) error) error {
	_, err := s.store.DiscardAudio(ctx, meetings.NewDiscard{
		Organization: organizations.ID(s.first.organization), Meeting: meetings.MeetingID(meeting), Transcript: choice, At: storeNow(),
		Record: audit.Record{
			ID: uuid.NewString(), Actor: identity.UserID(s.first.user), Action: audit.ActionAudioAndTranscriptDiscarded,
			OrganizationID: s.first.organization, OccurredAt: storeNow(), MeetingID: meeting,
		},
	}, deleteFiles)
	return err
}

func TestIntegrationErasingTheTranscriptWithTheAudioLeavesNothingOfItAndTouchesNoOther(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id, neighbour := s.corrected(ctx, t), s.corrected(ctx, t)
	before := s.count(ctx, t, countDependents, neighbour)
	failure := errors.New("disk failure")

	failed := s.discardWith(ctx, id, meetings.TranscriptErased, func(context.Context) error { return failure })
	kept := s.count(ctx, t, countDependents, id)
	err := s.discardWith(ctx, id, meetings.TranscriptErased, func(context.Context) error { return nil })

	if !errors.Is(failed, failure) || kept != before {
		t.Errorf("a failed discard: %v, %d rows are left, want %d", failed, kept, before)
	}
	if left := s.count(ctx, t, countDependents, id); err != nil || left != 0 {
		t.Errorf("%d rows are left (%v)", left, err)
	}
	if other := s.count(ctx, t, countDependents, neighbour); other != before || before < 5 {
		t.Errorf("another meeting has %d rows, want %d", other, before)
	}
}

func TestIntegrationAReadyTranscriptNeedsAChoiceAndNothingIsErasedWithoutIt(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id := s.corrected(ctx, t)
	before, called := s.count(ctx, t, countDependents, id), false

	err := s.discardWith(ctx, id, meetings.TranscriptUndecided, func(context.Context) error { called = true; return nil })

	if !errors.Is(err, meetings.ErrTranscriptUndecided) || called || s.count(ctx, t, countDependents, id) != before {
		t.Errorf("undecided: %v, files deleted %v", err, called)
	}
	if err := s.discardWith(ctx, id, meetings.TranscriptKept, func(context.Context) error { called = true; return nil }); err != nil || !called {
		t.Errorf("keeping it: %v, files deleted %v", err, called)
	}
	if found := s.transcript(ctx, t, s.first, id); found.Status != transcripts.StatusReady || s.count(ctx, t, countDependents, id) != before {
		t.Errorf("the kept Transcript is %+v", found)
	}
}

func TestIntegrationAMeetingWithoutATranscriptNeedsNoChoiceEvenWhenAnotherHasOne(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	s.completed(ctx, t, s.first)
	id := s.seedRecorded(ctx, t, s.first, "available", storeNow())

	err := s.discardWith(ctx, id, meetings.TranscriptUndecided, func(context.Context) error { return nil })

	if state := s.audioState(ctx, t, id); err != nil || state != "discarded" {
		t.Errorf("the audio is %s (%v)", state, err)
	}
}

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func TestIntegrationAFinishKeepsTheSegmentsAClosedTakeoverAlreadyDeclared(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "first")
	for number := 1; number <= 2; number++ {
		if err := s.accept(ctx, t, 1, number, time.Duration(number-1)*5*time.Second); err != nil {
			t.Fatalf("accept: %v", err)
		}
	}
	next, err := s.store.TakeOverRecording(ctx, s.takeover("second"))
	if err != nil || s.accept(ctx, t, next, 1, 20*time.Second) != nil {
		t.Fatalf("takeover %d (%v)", next, err)
	}
	finish := meetings.NewFinish{
		Organization: s.meeting.Organization, Meeting: s.meeting.ID, At: storeNow().Add(time.Minute),
		Segments: []meetings.SegmentDeclaration{{Segment: 1, Chunks: 5, End: 30 * time.Second}, {Segment: next, Chunks: 1, End: 25 * time.Second}},
		Record:   meetingRecordFor(s.first, s.meeting, audit.ActionRecordingFinished),
	}

	finished, err := s.store.FinishRecording(ctx, finish)

	kept := s.closedSegments(ctx, t)
	if err != nil || finished.Status != meetings.StatusRecorded || len(kept) != 2 || kept[0].Chunks != 2 {
		t.Fatalf("finish %+v (%v), segments %+v", finished.Status, err, kept)
	}
}

func TestIntegrationATakeoverWaitsForAnyTransactionHoldingTheMeetingRow(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "first")
	holder, err := s.database.owner.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if _, err := holder.Exec(ctx, `SELECT 1 FROM meetings WHERE id = $1 FOR NO KEY UPDATE`, string(s.meeting.ID)); err != nil {
		t.Fatalf("lock: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.store.TakeOverRecording(ctx, s.takeover("second"))
		done <- err
	}()

	select {
	case err := <-done:
		t.Fatalf("the takeover finished while another transaction held the meeting: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("takeover after release: %v", err)
	}
}

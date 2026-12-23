package postgres_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func gapsOf(t *testing.T, ctx context.Context, s participantSetting) []meetings.Span {
	t.Helper()
	timeline, err := s.store.RecordingTimeline(ctx, s.meeting.Organization, s.meeting.ID)
	if err != nil {
		t.Fatalf("timeline: %v", err)
	}
	return meetings.CoverageOf(timeline.Segments, timeline.Pauses, timeline.End).Gaps
}

func TestIntegrationAMeetingWhoseClosedSegmentHasAHoleReachesRecordedAndShowsTheHoleAsAGap(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "first")
	for _, number := range []int{1, 3} {
		if err := s.accept(ctx, t, 1, number, time.Duration(number-1)*5*time.Second); err != nil {
			t.Fatalf("accept: %v", err)
		}
	}
	next, err := s.store.TakeOverRecording(ctx, s.takeover("second"))
	if err != nil || s.accept(ctx, t, next, 1, 15*time.Second) != nil {
		t.Fatalf("takeover %d (%v)", next, err)
	}
	finish := meetings.NewFinish{
		Organization: s.meeting.Organization, Meeting: s.meeting.ID, At: storeNow().Add(time.Minute),
		Segments: []meetings.SegmentDeclaration{{Segment: next, Chunks: 1, End: 20 * time.Second}},
		Record:   meetingRecordFor(s.first, s.meeting, audit.ActionRecordingFinished),
	}

	finished, err := s.store.FinishRecording(ctx, finish)
	late := s.accept(ctx, t, 1, 2, 5*time.Second)

	wantHole := meetings.Span{Start: 5 * time.Second, End: 10 * time.Second}
	if err != nil || finished.Status != meetings.StatusRecorded || !slices.Contains(gapsOf(t, ctx, s), wantHole) {
		t.Fatalf("finish %+v (%v), gaps %+v, want %+v among them", finished, err, gapsOf(t, ctx, s), wantHole)
	}
	if !errors.Is(late, meetings.ErrChunkNotExpected) {
		t.Fatalf("a chunk the platform closed the segment without was accepted: %v", late)
	}
}

func TestIntegrationAChunkTheClosedSegmentWillNeverGetIsRefusedWhileTheMeetingUploads(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "first")
	for _, number := range []int{1, 3} {
		if err := s.accept(ctx, t, 1, number, time.Duration(number-1)*5*time.Second); err != nil {
			t.Fatalf("accept: %v", err)
		}
	}
	next, err := s.store.TakeOverRecording(ctx, s.takeover("second"))
	if err != nil || s.accept(ctx, t, next, 1, 15*time.Second) != nil {
		t.Fatalf("takeover %d (%v)", next, err)
	}
	finish := meetings.NewFinish{
		Organization: s.meeting.Organization, Meeting: s.meeting.ID, At: storeNow().Add(time.Minute),
		Segments: []meetings.SegmentDeclaration{{Segment: next, Chunks: 2, End: 25 * time.Second}},
		Record:   meetingRecordFor(s.first, s.meeting, audit.ActionRecordingFinished),
	}
	if finished, err := s.store.FinishRecording(ctx, finish); err != nil || finished.Status != meetings.StatusUploading {
		t.Fatalf("finish %s (%v)", finished.Status, err)
	}

	refused := s.accept(ctx, t, 1, 2, 5*time.Second)
	awaited := s.accept(ctx, t, next, 2, 20*time.Second)

	if !errors.Is(refused, meetings.ErrChunkNotExpected) || awaited != nil || s.status(ctx, t) != meetings.StatusRecorded {
		t.Fatalf("hole chunk %v, awaited chunk %v, status %s", refused, awaited, s.status(ctx, t))
	}
}

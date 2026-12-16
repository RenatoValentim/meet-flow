package main

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

const segmentEndMismatch = "recording_segment_end_mismatch"

func TestAcceptanceACaptureThatDiedBeforeTheFinishLeavesAGapUpToTheFinishAndNeverShowsAsComplete(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"))
	s.m.h.clock.advance(30 * time.Minute)

	finished := s.finishNow(finishBody(declaredSegment{1, 1, 600000}))

	view := viewOf(t, finished)
	if finished.status != http.StatusOK || view.Status != "recorded" || view.Recording == nil || view.Recording.Complete ||
		view.Recording.DurationMillis != 600000 || len(view.Recording.Gaps) != 1 ||
		view.Recording.Gaps[0].StartMillis != 600000 || view.Recording.Gaps[0].EndMillis != 1800000 {
		t.Fatalf("finish: %d %s", finished.status, finished.body)
	}
	if read := s.read(); read.Recording == nil || read.Recording.Complete || len(read.Recording.Gaps) != 1 {
		t.Fatalf("a later read shows %+v", read.Recording)
	}
}

func TestAcceptanceAPauseTimedByTheServerAndSegmentsTimedByTheDeviceLeaveNoGapWhenTheClocksDifferByAFewSeconds(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"))
	s.m.h.clock.advance(time.Minute)
	s.m.pauseRecording(s.collaborator.session, s.meeting)
	s.m.h.clock.advance(40 * time.Second)
	s.m.resumeRecording(s.collaborator.session, s.meeting)
	s.sendAll(t, s.chunkAt(2, 1, 101500, "b"))
	s.m.h.clock.advance(10 * time.Second)

	finished := s.finishNow(finishBody(declaredSegment{1, 1, 59000}, declaredSegment{2, 1, 110000}))

	view := viewOf(t, finished)
	if finished.status != http.StatusOK || view.Recording == nil || !view.Recording.Complete || len(view.Recording.Gaps) != 0 {
		t.Fatalf("finish: %d %s", finished.status, finished.body)
	}
}

func TestAcceptanceASegmentEndBeforeItsLastChunkOrAfterTheFinishMomentIsRefusedAndChangesNothing(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"), s.chunkAt(1, 2, 10000, "b"))
	s.m.h.clock.advance(time.Minute)

	beforeLastChunk := s.finishNow(finishBody(declaredSegment{1, 2, 9999}))
	afterFinish := s.finishNow(finishBody(declaredSegment{1, 2, 60001}))

	for name, res := range map[string]apiResponse{"before the last chunk": beforeLastChunk, "after the finish moment": afterFinish} {
		if res.status != http.StatusConflict || res.errorCode(t) != segmentEndMismatch || !strings.Contains(string(res.body), "Nothing was changed") {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if s.status(t) != "recording" || s.segments(t) != 0 || s.records(t, s.meeting, recordingFinished) != 0 {
		t.Fatalf("status %s, segments %d", s.status(t), s.segments(t))
	}
	if ok := s.finishNow(finishBody(declaredSegment{1, 2, 60000})); ok.status != http.StatusOK || viewOf(t, ok).Status != "recorded" {
		t.Fatalf("a correct finish after the refusals: %d %s", ok.status, ok.body)
	}
}

func TestAcceptanceAnAutomaticStopLeavesAGapFromTheLastAudioHeldToTheDeadline(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"), s.chunkAt(1, 2, 5000, "b"))
	s.m.h.clock.advance(90 * time.Minute)

	s.m.h.stopOverdueRecordings(t)

	view := s.read()
	if view.Status != "recorded" || view.Recording == nil || view.Recording.Complete || len(view.Recording.Gaps) != 1 ||
		view.Recording.Gaps[0].StartMillis != 10000 || view.Recording.Gaps[0].EndMillis != 5400000 {
		t.Fatalf("view %+v, recording %+v", view, view.Recording)
	}
}

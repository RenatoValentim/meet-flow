package main

import (
	"encoding/json"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"net/http"
	"testing"
	"time"
)

func nextSegmentOf(t *testing.T, res apiResponse) int {
	t.Helper()
	var taken struct {
		NextSegment int `json:"next_segment"`
	}
	if err := json.Unmarshal(res.body, &taken); err != nil {
		t.Fatalf("decode %q: %v", res.body, err)
	}
	return taken.NextSegment
}

func TestAcceptanceTheNewDeviceFinishesWithItsOwnSegmentsAndTheAudioTheOldOneNeverSentIsAGap(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"), s.chunkAt(1, 2, 5000, "b"))
	s.m.h.clock.advance(time.Minute)

	taken := s.m.takeOverRecording(s.collaborator.session, s.meeting)

	next := nextSegmentOf(t, taken)
	if taken.status != http.StatusOK || next != 2 {
		t.Fatalf("takeover: %d %s", taken.status, taken.body)
	}
	fresh := s.chunkAt(next, 1, 40000, "c")
	fresh.secret = taken.field(t, "recording_device_secret")
	s.sendAll(t, fresh)
	s.m.h.clock.advance(10 * time.Second)

	finished := s.finishNow(finishBody(declaredSegment{next, 1, 45000}))

	view := viewOf(t, finished)
	if finished.status != http.StatusOK || view.Status != "recorded" || view.Recording == nil || view.Recording.Complete {
		t.Fatalf("finish: %d %s", finished.status, finished.body)
	}
	gapBetweenDevices := false
	for _, gap := range view.Recording.Gaps {
		gapBetweenDevices = gapBetweenDevices || (gap.StartMillis == 10000 && gap.EndMillis == 40000)
	}
	if !gapBetweenDevices {
		t.Fatalf("the audio the old device never sent is not a gap: %s", finished.body)
	}
}

func TestAcceptanceAChunkForASegmentTheTakeoverClosedIsRefusedForTheNewDeviceToo(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"))
	taken := s.m.takeOverRecording(s.collaborator.session, s.meeting)
	late := s.chunkAt(1, 2, 5000, "b")
	late.secret = taken.field(t, "recording_device_secret")

	res := s.send(late)

	if res.status != http.StatusConflict || res.errorCode(t) != chunkNotExpected {
		t.Fatalf("late chunk: %d %s", res.status, res.body)
	}
}

func TestAcceptanceTheRecordingDeadlineKeepsTheMillisecondsOfTheStartSoADeviceCanCountFromIt(t *testing.T) {
	setting := newMeetingSetting(t)
	setting.m.h.clock.advance(250 * time.Millisecond)
	s := startedAudioSetting(t, setting)

	read := s.m.readMeeting(s.collaborator.session, s.meeting)

	var meeting struct {
		Deadline string `json:"recording_deadline"`
	}
	if err := json.Unmarshal(read.body, &meeting); err != nil {
		t.Fatalf("decode %q: %v", read.body, err)
	}
	want := s.started.Add(meetings.RecordingLimit).UTC().Format("2006-01-02T15:04:05.000Z07:00")
	if meeting.Deadline != want {
		t.Fatalf("deadline %q, want %q", meeting.Deadline, want)
	}
}

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

const (
	recordingStoppedAutomatically = "recording_stopped_automatically"
	selectAutoStopActor           = `SELECT count(*) FROM audit_records a
		JOIN meetings mt ON mt.id = a.meeting_id JOIN memberships m ON m.id = mt.organizer_membership_id
		WHERE a.meeting_id = $1 AND a.action = $2 AND a.actor_user_id = m.user_id AND a.changed_fields = '{}'`
)

func (h *harness) stopOverdueRecordings(t *testing.T) {
	t.Helper()
	if _, err := h.meetings.StopOverdue(context.Background()); err != nil {
		t.Fatalf("stop overdue recordings: %v", err)
	}
}

func (s audioSetting) deadline(t *testing.T) *time.Time {
	t.Helper()
	var view struct {
		Deadline *time.Time `json:"recording_deadline"`
	}
	if err := json.Unmarshal(s.m.readMeeting(s.collaborator.session, s.meeting).body, &view); err != nil {
		t.Fatalf("decode deadline: %v", err)
	}
	return view.Deadline
}

func TestAcceptanceAMeetingShowsItsDeadlineWhileRecordingOrPausedAndNotAfterFinishing(t *testing.T) {
	s := newAudioSetting(t)
	started := s.m.h.clock.Now()
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"))
	s.m.h.clock.advance(time.Minute)

	recording := s.deadline(t)
	s.m.pauseRecording(s.collaborator.session, s.meeting)
	paused := s.deadline(t)
	s.m.resumeRecording(s.collaborator.session, s.meeting)
	s.finish(finishBody(declaredSegment{1, 1, 5000}))
	finished := s.deadline(t)

	want := started.Add(90 * time.Minute)
	if recording == nil || !recording.Equal(want) || paused == nil || !paused.Equal(want) || finished != nil {
		t.Fatalf("deadline %v while recording, %v while paused, %v once finished, want %v", recording, paused, finished, want)
	}
}

func TestAcceptanceAtTheDeadlineTheMeetingIsFinishedByItsOrganizerWithAnAuditRecordEvenWithNobodyUsingThePlatform(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"), s.chunkAt(1, 2, 5000, "b"))
	s.m.h.clock.advance(90*time.Minute - time.Second)
	s.m.h.stopOverdueRecordings(t)
	early := s.status(t)

	s.m.h.clock.advance(time.Second)
	s.m.h.stopOverdueRecordings(t)
	s.m.h.stopOverdueRecordings(t)

	view := s.read()
	var records, byOrganizer, finishRecords int
	pool := s.m.h.pool
	if err := pool.QueryRow(t.Context(), countMeetingRecords, s.meeting, recordingStoppedAutomatically).Scan(&records); err != nil {
		t.Fatalf("count records: %v", err)
	}
	if err := pool.QueryRow(t.Context(), selectAutoStopActor, s.meeting, recordingStoppedAutomatically).Scan(&byOrganizer); err != nil {
		t.Fatalf("count organizer records: %v", err)
	}
	if err := pool.QueryRow(t.Context(), countMeetingRecords, s.meeting, recordingFinished).Scan(&finishRecords); err != nil {
		t.Fatalf("count finish records: %v", err)
	}
	if early != "recording" || view.Status != "recorded" || records != 1 || byOrganizer != 1 || finishRecords != 0 {
		t.Fatalf("status %s then %s, automatic records %d by the organizer %d, finish records %d", early, view.Status, records, byOrganizer, finishRecords)
	}
	if view.Recording == nil || view.Recording.DurationMillis != 10000 {
		t.Fatalf("recording %+v", view.Recording)
	}
}

func TestAcceptanceAnAutomaticStopWithAChunkMissingRecordsTheHoleAsAGapAndNeverShowsAsComplete(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"), s.chunkAt(1, 3, 10000, "c"), s.chunkAt(2, 1, 40000, "d"))
	s.m.h.clock.advance(time.Minute)
	s.m.pauseRecording(s.collaborator.session, s.meeting)
	s.m.h.clock.advance(90 * time.Minute)

	s.m.h.stopOverdueRecordings(t)

	view := s.read()
	if view.Status != "recorded" || view.Recording == nil || view.Recording.Complete || len(view.Recording.Gaps) != 3 ||
		view.Recording.Gaps[0].StartMillis != 5000 || view.Recording.Gaps[0].EndMillis != 10000 ||
		view.Recording.Gaps[1].StartMillis != 15000 || view.Recording.Gaps[1].EndMillis != 40000 ||
		view.Recording.Gaps[2].StartMillis != 40001 || view.Recording.Gaps[2].EndMillis != 60000 {
		t.Fatalf("view %+v, recording %+v", view, view.Recording)
	}
	late := s.send(s.chunkAt(1, 4, 15000, "e"))
	missing := s.send(s.chunkAt(1, 2, 5000, "b"))
	if late.status != http.StatusConflict || missing.status != http.StatusConflict {
		t.Fatalf("a chunk the device never declared: %d %s, the chunk the platform closed without: %d %s", late.status, late.body, missing.status, missing.body)
	}
}

func TestAcceptanceARecordingWithNoAudioStopsAutomaticallyWithoutShowingAsComplete(t *testing.T) {
	s := newAudioSetting(t)
	s.m.h.clock.advance(90 * time.Minute)

	s.m.h.stopOverdueRecordings(t)

	view := s.read()
	if view.Status != "recorded" || view.Recording == nil || view.Recording.Complete || view.Recording.DurationMillis != 0 {
		t.Fatalf("view %+v, recording %+v", view, view.Recording)
	}
}

func TestAcceptanceAChunkReceivedAfterTheDeadlineIsRefusedEvenBeforeTheAutomaticStopRuns(t *testing.T) {
	s := newAudioSetting(t)
	s.m.h.clock.advance(90 * time.Minute)

	res := s.send(s.chunkAt(1, 1, 0, "late"))

	if res.status != http.StatusConflict || s.rows(t) != 0 {
		t.Fatalf("late chunk: %d %s, rows %d", res.status, res.body, s.rows(t))
	}
}

func TestAcceptanceOnlyARecordingPastItsOwnDeadlineIsStopped(t *testing.T) {
	a := newAudioSetting(t)
	a.sendAll(t, a.chunkAt(1, 1, 0, "a"))
	a.m.h.clock.advance(30 * time.Minute)
	b := a.anotherRecording(t)
	a.m.h.clock.advance(60 * time.Minute)

	a.m.h.stopOverdueRecordings(t)

	if a.status(t) != "recorded" || b.status(t) != "recording" {
		t.Fatalf("a %s, b %s", a.status(t), b.status(t))
	}
}

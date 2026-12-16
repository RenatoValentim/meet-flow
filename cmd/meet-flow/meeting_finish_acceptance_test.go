package main

import (
	"net/http"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"
)

const recordingFinished = "recording_finished"

func TestAcceptanceAnInterruptionBecomesAGapAndTheMeetingNeverShowsAsComplete(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"), s.chunkAt(1, 2, 5000, "b"), s.chunkAt(2, 1, 40000, "c"))

	finished := s.finish(finishBody(declaredSegment{1, 2, 10000}, declaredSegment{2, 1, 50000}))

	view := viewOf(t, finished)
	if finished.status != http.StatusOK || view.Status != "recorded" || view.AudioState == nil || *view.AudioState != "available" {
		t.Fatalf("finish: %d %s", finished.status, finished.body)
	}
	if view.Recording == nil || view.Recording.Complete || view.Recording.DurationMillis != 20000 || len(view.Recording.Gaps) != 1 ||
		view.Recording.Gaps[0].StartMillis != 10000 || view.Recording.Gaps[0].EndMillis != 40000 {
		t.Fatalf("recording %+v", view.Recording)
	}
	for name, session := range map[string]string{"manager": s.manager.session, "reader": s.reader.session, "auditor": s.auditor.session} {
		read := viewOf(t, s.m.readMeeting(session, s.meeting))
		if !reflect.DeepEqual(read, view) {
			t.Errorf("%s reads %+v, not %+v", name, read.Recording, view.Recording)
		}
	}
}

func TestAcceptanceTimeThePausesExplainIsNotAGapAndTheMeetingShowsAsComplete(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"), s.chunkAt(1, 2, 5000, "b"))
	s.m.h.clock.advance(10 * time.Second)
	s.m.pauseRecording(s.collaborator.session, s.meeting)
	s.m.h.clock.advance(30 * time.Second)
	s.m.resumeRecording(s.collaborator.session, s.meeting)
	s.sendAll(t, s.chunkAt(2, 1, 40000, "c"))

	finished := s.finish(finishBody(declaredSegment{1, 2, 10000}, declaredSegment{2, 1, 50000}))

	view := viewOf(t, finished)
	if finished.status != http.StatusOK || view.Status != "recorded" || view.Recording == nil || !view.Recording.Complete ||
		len(view.Recording.Gaps) != 0 || view.Recording.DurationMillis != 20000 {
		t.Fatalf("finish: %d %s", finished.status, finished.body)
	}
}

func TestAcceptanceFinishingWithChunksStillOnThePhoneWaitsInUploadingUntilTheLastOneArrives(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"), s.chunkAt(1, 3, 10000, "c"))

	finished := s.finish(finishBody(declaredSegment{1, 3, 15000}))
	waiting := s.read()
	first := s.send(s.chunkAt(1, 2, 5000, "b"))
	done := s.read()

	if finished.status != http.StatusOK || viewOf(t, finished).Status != "uploading" || waiting.Status != "uploading" || waiting.AudioState != nil {
		t.Fatalf("finish: %d %s, read %+v", finished.status, finished.body, waiting)
	}
	if waiting.Recording == nil || waiting.Recording.Complete {
		t.Fatalf("an uploading meeting shows as complete: %+v", waiting.Recording)
	}
	if first.status != http.StatusCreated || done.Status != "recorded" || done.AudioState == nil || *done.AudioState != "available" ||
		done.Recording == nil || !done.Recording.Complete || done.Recording.DurationMillis != 15000 {
		t.Fatalf("last chunk: %d %s, read %+v", first.status, first.body, done)
	}
}

func TestAcceptanceFinishingAPausedRecordingClosesItsPauseAndWaitsForNothingWhenAllChunksArrived(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"))
	s.m.h.clock.advance(time.Minute)
	s.m.pauseRecording(s.collaborator.session, s.meeting)
	s.m.h.clock.advance(time.Minute)

	finished := s.finish(finishBody(declaredSegment{1, 1, 5000}))

	var open int
	if err := s.m.h.pool.QueryRow(t.Context(), `SELECT count(*) FROM recording_pauses WHERE meeting_id = $1 AND resumed_at IS NULL`, s.meeting).Scan(&open); err != nil {
		t.Fatalf("count open pauses: %v", err)
	}
	if finished.status != http.StatusOK || viewOf(t, finished).Status != "recorded" || open != 0 {
		t.Fatalf("finish: %d %s, open pauses %d", finished.status, finished.body, open)
	}
}

func TestAcceptanceFinishingAgainChangesNothingAndCreatesNothing(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"))
	body := finishBody(declaredSegment{1, 2, 10000})
	for _, stage := range []string{"uploading", "recorded"} {
		first := s.finish(body)
		before := s.records(t, s.meeting, recordingFinished)
		again := s.finish(body)
		different := s.finish(finishBody(declaredSegment{1, 9, 90000}))

		if first.status != http.StatusOK || again.status != http.StatusOK || different.status != http.StatusOK ||
			string(again.body) != string(first.body) || string(different.body) != string(first.body) {
			t.Fatalf("%s: first %d %s, again %d %s, different %d %s", stage, first.status, first.body, again.status, again.body, different.status, different.body)
		}
		if viewOf(t, again).Status != stage || s.records(t, s.meeting, recordingFinished) != before || before != 1 {
			t.Fatalf("%s: status %s, audit records %d then %d", stage, viewOf(t, again).Status, before, s.records(t, s.meeting, recordingFinished))
		}
		if stage == "uploading" {
			s.sendAll(t, s.chunkAt(1, 2, 5000, "b"))
		}
	}
	if s.rows(t) != 2 || len(s.storedFiles(t)) != 2 {
		t.Fatalf("rows %d, files %d", s.rows(t), len(s.storedFiles(t)))
	}
}

func (s audioSetting) anotherRecording(t *testing.T) audioSetting {
	t.Helper()
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	started := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+s.publishOwnNotice(t, "Outra gravacao")+`"}`)
	if started.status != http.StatusCreated {
		t.Fatalf("start another recording: %d %s", started.status, started.body)
	}
	other := s
	other.meeting, other.secret, other.started = id, started.field(t, "recording_device_secret"), s.m.h.clock.Now()
	return other
}

func TestAcceptanceFinishingAndUploadingOneRecordingNeverTouchesAnotherOfTheSameOrganization(t *testing.T) {
	a := newAudioSetting(t)
	a.sendAll(t, a.chunkAt(1, 1, 0, "a"), a.chunkAt(1, 2, 5000, "b"), a.chunkAt(2, 1, 40000, "c"))
	a.m.h.clock.advance(10 * time.Second)
	b := a.anotherRecording(t)
	b.sendAll(t, b.chunkAt(1, 1, 100000, "x"))

	aFinished := a.finish(finishBody(declaredSegment{1, 2, 10000}, declaredSegment{2, 2, 50000}))
	b.m.h.clock.advance(15 * time.Second)
	b.m.pauseRecording(b.collaborator.session, b.meeting)
	b.m.h.clock.advance(10 * time.Second)
	b.m.resumeRecording(b.collaborator.session, b.meeting)
	bFinished := b.finish(finishBody(declaredSegment{1, 2, 110000}))
	aWaiting := a.read()
	last := a.send(a.chunkAt(2, 2, 45000, "d"))

	if aFinished.status != http.StatusOK || viewOf(t, aFinished).Status != "uploading" || viewOf(t, bFinished).Status != "uploading" {
		t.Fatalf("finish a: %d %s, finish b: %d %s", aFinished.status, aFinished.body, bFinished.status, bFinished.body)
	}
	if aWaiting.Recording == nil || aWaiting.Recording.DurationMillis != 20000 || len(aWaiting.Recording.Gaps) != 1 {
		t.Fatalf("a while waiting %+v", aWaiting.Recording)
	}
	if last.status != http.StatusCreated || a.status(t) != "recorded" || b.status(t) != "uploading" {
		t.Fatalf("last chunk %d %s, status of a %s, status of b %s", last.status, last.body, a.status(t), b.status(t))
	}
	if done := a.read(); done.Recording == nil || done.Recording.DurationMillis != 20000 || len(done.Recording.Gaps) != 1 ||
		done.Recording.Gaps[0].StartMillis != 10000 || done.Recording.Gaps[0].EndMillis != 40000 {
		t.Fatalf("a recorded %+v", done.Recording)
	}
}

func TestAcceptanceTheLastMissingChunksArrivingTogetherStillMakeTheMeetingRecorded(t *testing.T) {
	const missing = 30
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "first"))
	s.finish(finishBody(declaredSegment{1, missing + 1, 50000}))

	var wait sync.WaitGroup
	statuses := make([]int, missing)
	for i := range statuses {
		wait.Add(1)
		go func() {
			defer wait.Done()
			statuses[i] = s.send(s.chunkAt(1, i+2, (i+1)*5000, "late "+strconv.Itoa(i))).status
		}()
	}
	wait.Wait()

	if s.status(t) != "recorded" || s.rows(t) != missing+1 {
		t.Fatalf("status %s, rows %d, answers %v", s.status(t), s.rows(t), statuses)
	}
}

package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"
)

const (
	finishPath          = "/finish"
	finishDenied        = "finish_denied"
	meetingNotFinishing = "meeting_not_finishable"
	invalidFinish       = "invalid_finish"
	declarationMismatch = "recording_declaration_mismatch"
	chunkNotExpected    = "chunk_not_expected"
	selectMeetingStatus = `SELECT status FROM meetings WHERE id = $1`
)

type declaredSegment struct {
	segment, chunks, endMillis int
}

func finishBody(segments ...declaredSegment) string {
	type declaration struct {
		Segment   int `json:"segment"`
		Chunks    int `json:"chunks"`
		EndMillis int `json:"end_offset_ms"`
	}
	declared := make([]declaration, len(segments))
	for i, s := range segments {
		declared[i] = declaration{Segment: s.segment, Chunks: s.chunks, EndMillis: s.endMillis}
	}
	body, err := json.Marshal(struct {
		Segments []declaration `json:"segments"`
	}{declared})
	if err != nil {
		panic(err)
	}
	return string(body)
}

type recordingView struct {
	Status     string  `json:"status"`
	AudioState *string `json:"audio_state"`
	Recording  *struct {
		DurationMillis int64 `json:"duration_ms"`
		Complete       bool  `json:"complete"`
		Gaps           []struct {
			StartMillis int64 `json:"start_ms"`
			EndMillis   int64 `json:"end_ms"`
		} `json:"gaps"`
	} `json:"recording"`
}

func viewOf(t *testing.T, res apiResponse) recordingView {
	t.Helper()
	var view recordingView
	if err := json.Unmarshal(res.body, &view); err != nil {
		t.Fatalf("decode %q: %v", res.body, err)
	}
	return view
}

func (m *member) finishRecording(session, meeting, body string) apiResponse {
	return m.h.request(http.MethodPost, organizationURL+m.organization+meetingsPath+"/"+meeting+finishPath, session, body)
}

func (s audioSetting) chunkAt(segment, number, offsetMillis int, audio string) chunk {
	c := s.chunk(segment, number, audio)
	c.offsetMillis = strconv.Itoa(offsetMillis)
	return c
}

func (s audioSetting) sendAll(t *testing.T, chunks ...chunk) {
	t.Helper()
	for _, c := range chunks {
		if res := s.send(c); res.status != http.StatusCreated {
			t.Fatalf("send chunk %d/%d: %d %s", c.segment, c.number, res.status, res.body)
		}
	}
}

func (s audioSetting) finish(body string) apiResponse {
	s.waitForTheAudioToEnd(body)
	return s.finishNow(body)
}

func (s audioSetting) finishNow(body string) apiResponse {
	return s.m.finishRecording(s.collaborator.session, s.meeting, body)
}

func (s audioSetting) waitForTheAudioToEnd(body string) {
	var declared struct {
		Segments []struct {
			EndMillis int `json:"end_offset_ms"`
		} `json:"segments"`
	}
	if err := json.Unmarshal([]byte(body), &declared); err != nil {
		return
	}
	var last time.Duration
	for _, segment := range declared.Segments {
		last = max(last, time.Duration(segment.EndMillis)*time.Millisecond)
	}
	if wait := s.started.Add(last).Sub(s.m.h.clock.Now()); wait > 0 {
		s.m.h.clock.advance(wait)
	}
}

func (s audioSetting) read() recordingView {
	return viewOf(s.m.h.t, s.m.readMeeting(s.collaborator.session, s.meeting))
}

func (s audioSetting) status(t *testing.T) string {
	t.Helper()
	var status string
	if err := s.m.h.pool.QueryRow(t.Context(), selectMeetingStatus, s.meeting).Scan(&status); err != nil {
		t.Fatalf("read status: %v", err)
	}
	return status
}

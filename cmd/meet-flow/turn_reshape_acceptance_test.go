package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

func (s transcriptSetting) reshape(method, session, turn, change, body string) apiResponse {
	url := organizationURL + s.m.organization + meetingsPath + "/" + s.meeting + transcriptPath + "/turns/" + turn + "/" + change
	return s.m.h.request(method, url, session, body)
}

func (s transcriptSetting) spokenBy(t *testing.T) string {
	t.Helper()
	said := ""
	for _, entry := range s.transcriptAs(t, s.reader.session).Entries {
		if entry.Kind == "turn" {
			said += entry.Turn.Voice + ": " + entry.Turn.Text + " | "
		}
	}
	return said
}

func newMixedUpSetting(t *testing.T) transcriptSetting {
	t.Helper()
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)
	s.speech.speech = transcripts.Speech{SpeakersMatchAcrossSegments: true, Turns: []transcripts.SpokenTurn{
		{Segment: 1, End: 4 * time.Second, Speaker: "x", Text: "Tudo bem? Tudo."},
		{Segment: 1, Start: 4 * time.Second, End: 5 * time.Second, Speaker: "y", Text: "E você?"},
		{Segment: 2, End: time.Second, Speaker: "x", Text: "Voltei."},
	}}
	s.transcribe(t)
	return s
}

func TestAcceptanceWhoSpokeIsFixedBySplittingGivingAndJoiningTurnsRF052(t *testing.T) {
	s := newMixedUpSetting(t)
	editor := s.collaborator.session

	for _, step := range []struct{ method, turn, change, body, want string }{
		{http.MethodPost, "1", "split", `{"at":9,"version":0}`, "A: Tudo bem? | A: Tudo. | B: E você? | A: Voltei. | "},
		{http.MethodPut, "4", "voice", `{"voice":"B","version":1}`, "A: Tudo bem? | B: Tudo. | B: E você? | A: Voltei. | "},
		{http.MethodPost, "4", "join", `{"version":2,"next":2,"next_version":0}`, "A: Tudo bem? | B: Tudo. E você? | A: Voltei. | "},
		{http.MethodPut, "3", "voice", `{"voice":"","version":0}`, "A: Tudo bem? | B: Tudo. E você? | C: Voltei. | "},
	} {
		res := s.reshape(step.method, editor, step.turn, step.change, step.body)
		if got := s.spokenBy(t); res.status != http.StatusOK || got != step.want {
			t.Fatalf("%s of turn %s: %d %s, read %q", step.change, step.turn, res.status, res.body, got)
		}
	}
	if turn := s.transcriptAs(t, editor).Entries[1]; turn.StartMillis != 2400 || turn.EndMillis != 5000 || turn.Turn.OffsetMillis != 2400 {
		t.Errorf("the joined turn is at %+v", turn)
	}
	if got := s.records(t, s.meeting, "transcript_corrected"); got != 4 {
		t.Errorf("%d Audit Records", got)
	}
}

func TestAcceptanceAChangeOfTurnsIsRefusedWithItsReason(t *testing.T) {
	s := newMixedUpSetting(t)
	for name, c := range map[string]struct {
		session, method, turn, change, body, code string
		status                                    int
	}{
		"reader splits":        {s.reader.session, http.MethodPost, "1", "split", `{"at":9,"version":0}`, "edit_denied", http.StatusForbidden},
		"reader gives":         {s.reader.session, http.MethodPut, "1", "voice", `{"voice":"B","version":0}`, "edit_denied", http.StatusForbidden},
		"reader joins":         {s.reader.session, http.MethodPost, "1", "join", `{"version":0,"next":2,"next_version":0}`, "edit_denied", http.StatusForbidden},
		"other Department":     {s.outsider.session, http.MethodPost, "1", "split", `{"at":9,"version":0}`, meetingNotFound, http.StatusNotFound},
		"nowhere to split":     {s.manager.session, http.MethodPost, "1", "split", `{"at":0,"version":0}`, "invalid_split", http.StatusBadRequest},
		"outdated split":       {s.manager.session, http.MethodPost, "1", "split", `{"at":9,"version":1}`, "turn_changed", http.StatusConflict},
		"unknown voice":        {s.manager.session, http.MethodPut, "1", "voice", `{"voice":"F","version":0}`, "voice_not_found", http.StatusNotFound},
		"not a turn":           {s.manager.session, http.MethodPut, "x", "voice", `{"voice":"B","version":0}`, "turn_not_found", http.StatusNotFound},
		"join of two segments": {s.manager.session, http.MethodPost, "2", "join", `{"version":0,"next":3,"next_version":0}`, "turns_apart", http.StatusConflict},
	} {
		if res := s.reshape(c.method, c.session, c.turn, c.change, c.body); res.status != c.status || res.errorCode(t) != c.code {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if got := s.records(t, s.meeting, "transcript_corrected"); got != 0 {
		t.Errorf("%d Audit Records", got)
	}
}

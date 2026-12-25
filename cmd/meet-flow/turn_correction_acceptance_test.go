package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func (s transcriptSetting) correctTurn(session, turn string, version int, text string) apiResponse {
	url := organizationURL + s.m.organization + meetingsPath + "/" + s.meeting + transcriptPath + "/turns/" + turn + "/text"
	return s.m.h.request(http.MethodPut, url, session, fmt.Sprintf(`{"text":%q,"version":%d}`, text, version))
}

func TestAcceptanceACorrectionIsWhatEveryoneReadsAndAnOutdatedOneIsRefusedRF024(t *testing.T) {
	s := newVoicesSetting(t)

	corrected := s.correctTurn(s.collaborator.session, "2", 0, "Olá a todos.")
	outdated := s.correctTurn(s.manager.session, "2", 0, "Oi, gente.")
	seen := s.transcriptAs(t, s.reader.session)
	again := s.correctTurn(s.manager.session, "2", 1, "Oi, gente.")

	if corrected.status != http.StatusOK || !strings.Contains(string(corrected.body), "Olá a todos.") || again.status != http.StatusOK {
		t.Fatalf("corrected %d %s, again %d %s", corrected.status, corrected.body, again.status, again.body)
	}
	if outdated.status != http.StatusConflict || outdated.errorCode(t) != "turn_changed" {
		t.Errorf("outdated: %d %s", outdated.status, outdated.body)
	}
	if turn := seen.Entries[1].Turn; turn.Text != "Olá a todos." || turn.Version != 1 || turn.Number != 2 || turn.Voice != "B" || seen.Entries[0].Turn.Text != "Bom dia." {
		t.Errorf("a reader sees %+v", seen.Entries)
	}
	if last := s.transcriptAs(t, s.reader.session).Entries[1].Turn; last.Text != "Oi, gente." || last.Version != 2 {
		t.Errorf("then a reader sees %+v", last)
	}
	if got := s.records(t, s.meeting, "transcript_corrected"); got != 2 {
		t.Errorf("%d Audit Records", got)
	}
}

func TestAcceptanceOnlyWhoMayEditTheMeetingCorrectsIt(t *testing.T) {
	s := newVoicesSetting(t)
	for name, c := range map[string]struct {
		session, code string
		status        int
	}{
		"reader": {s.reader.session, "edit_denied", http.StatusForbidden}, "auditor": {s.auditor.session, "edit_denied", http.StatusForbidden},
		"other Department": {s.outsider.session, meetingNotFound, http.StatusNotFound},
	} {
		if res := s.correctTurn(c.session, "1", 0, "Mudei."); res.status != c.status || res.errorCode(t) != c.code {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if res := s.correctTurn("", "1", 0, "Mudei."); res.status != http.StatusUnauthorized {
		t.Errorf("unauthenticated: %d", res.status)
	}
	if got := s.transcriptAs(t, s.manager.session).Entries[0].Turn; got.Text != "Bom dia." || s.records(t, s.meeting, "transcript_corrected") != 0 {
		t.Errorf("turn %+v", got)
	}
}

func TestAcceptanceACorrectionIsRefusedWithWhatToDoNextAndTheLongestOneFits(t *testing.T) {
	s := newVoicesSetting(t)
	for name, c := range map[string]struct {
		res    apiResponse
		status int
		code   string
	}{
		"blank":        {s.correctTurn(s.manager.session, "1", 0, " "), http.StatusBadRequest, "invalid_turn_text"},
		"too long":     {s.correctTurn(s.manager.session, "1", 0, strings.Repeat("a", 10_001)), http.StatusBadRequest, "invalid_turn_text"},
		"far too long": {s.correctTurn(s.manager.session, "1", 0, strings.Repeat("a", 200_000)), http.StatusRequestEntityTooLarge, "request_too_large"},
		"unknown turn": {s.correctTurn(s.manager.session, "9", 0, "Oi."), http.StatusNotFound, "turn_not_found"},
	} {
		if c.res.status != c.status || c.res.errorCode(t) != c.code {
			t.Errorf("%s: %d %.200s", name, c.res.status, c.res.body)
		}
	}
	if res := s.correctTurn(s.manager.session, "1", 0, strings.Repeat("😀", 10_000)); res.status != http.StatusOK {
		t.Errorf("10,000 characters: %d %.200s", res.status, res.body)
	}
}

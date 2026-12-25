package main

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

func voiceNameURL(m *member, meeting, voice string) string {
	return organizationURL + m.organization + meetingsPath + "/" + meeting + transcriptPath + "/voices/" + voice + "/name"
}

func (s transcriptSetting) nameVoice(session, voice, name string) apiResponse {
	return s.m.h.request(http.MethodPut, voiceNameURL(s.m, s.meeting, voice), session, `{"name":"`+name+`"}`)
}

func (s transcriptSetting) unnameVoice(session, voice string) apiResponse {
	return s.m.h.request(http.MethodDelete, voiceNameURL(s.m, s.meeting, voice), session, "")
}

func newVoicesSetting(t *testing.T) transcriptSetting {
	t.Helper()
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)
	s.speech.speech = transcripts.Speech{SpeakersMatchAcrossSegments: true, Turns: []transcripts.SpokenTurn{
		{Segment: 1, End: time.Second, Speaker: "x", Text: "Bom dia."},
		{Segment: 1, Start: time.Second, End: 2 * time.Second, Speaker: "y", Text: "Oi."},
		{Segment: 2, End: time.Second, Speaker: "x", Text: "Voltei."},
	}}
	s.transcribe(t)
	return s
}

func TestAcceptanceANameAppliesToEveryTurnOfTheVoiceForEveryReaderAndCanBeTakenBackCA17CA18(t *testing.T) {
	s := newVoicesSetting(t)
	unnamed := s.transcriptAs(t, s.reader.session)

	named := s.nameVoice(s.collaborator.session, "A", " Ana Souza ")
	changed := s.nameVoice(s.manager.session, "A", "Ana Lima")
	seen := s.transcriptAs(t, s.reader.session)
	removed := s.unnameVoice(s.collaborator.session, "A")
	after := s.transcriptAs(t, s.reader.session)

	nobody := []voiceView{{Voice: "A"}, {Voice: "B"}}
	if !reflect.DeepEqual(unnamed.Voices, nobody) || !reflect.DeepEqual(after.Voices, nobody) || unnamed.CanCorrect {
		t.Errorf("before %+v, after %+v", unnamed.Voices, after.Voices)
	}
	if named.status != http.StatusOK || !strings.Contains(string(named.body), `"name":"Ana Souza"`) || changed.status != http.StatusOK || removed.status != http.StatusOK {
		t.Errorf("named %d %s, changed %d, removed %d", named.status, named.body, changed.status, removed.status)
	}
	if !reflect.DeepEqual(seen.Voices, []voiceView{{Voice: "A", Name: "Ana Lima"}, {Voice: "B"}}) || seen.Entries[0].Turn.Voice != "A" {
		t.Errorf("a reader sees %+v", seen)
	}
	if s.records(t, s.meeting, "voice_named") != 2 || s.records(t, s.meeting, "voice_unnamed") != 1 {
		t.Error("the Audit Records do not match the changes")
	}
}

func TestAcceptanceOnlyWhoMayEditTheMeetingNamesItsVoices(t *testing.T) {
	s := newVoicesSetting(t)
	for name, c := range map[string]struct {
		session, code string
		status        int
	}{
		"reader": {s.reader.session, "edit_denied", http.StatusForbidden}, "auditor": {s.auditor.session, "edit_denied", http.StatusForbidden},
		"other Department": {s.outsider.session, meetingNotFound, http.StatusNotFound},
	} {
		for _, res := range []apiResponse{s.nameVoice(c.session, "A", "Ana"), s.unnameVoice(c.session, "A")} {
			if res.status != c.status || res.errorCode(t) != c.code {
				t.Errorf("%s: %d %s", name, res.status, res.body)
			}
		}
	}
	if res := s.nameVoice("", "A", "Ana"); res.status != http.StatusUnauthorized {
		t.Errorf("unauthenticated: %d", res.status)
	}
	if got := s.transcriptAs(t, s.manager.session); !got.CanCorrect || got.Voices[0].Name != "" || s.records(t, s.meeting, "voice_named") != 0 {
		t.Errorf("transcript %+v", got)
	}
}

func TestAcceptanceAVoiceNameIsRefusedWithWhatToDoNext(t *testing.T) {
	s := newVoicesSetting(t)
	for name, c := range map[string]struct {
		res    apiResponse
		status int
		code   string
	}{
		"empty":         {s.nameVoice(s.manager.session, "A", "  "), http.StatusBadRequest, "invalid_voice_name"},
		"too long":      {s.nameVoice(s.manager.session, "A", strings.Repeat("a", 201)), http.StatusBadRequest, "invalid_voice_name"},
		"unknown voice": {s.nameVoice(s.manager.session, "C", "Ana"), http.StatusNotFound, "voice_not_found"},
		"not a voice":   {s.unnameVoice(s.manager.session, "a"), http.StatusNotFound, "voice_not_found"},
	} {
		if c.res.status != c.status || c.res.errorCode(t) != c.code {
			t.Errorf("%s: %d %s", name, c.res.status, c.res.body)
		}
	}
	if res := s.nameVoice(s.manager.session, "A", strings.Repeat("ã", 200)); res.status != http.StatusOK {
		t.Errorf("200 characters: %d %s", res.status, res.body)
	}
}

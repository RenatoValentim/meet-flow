package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const (
	audioDiscardedTranscriptKept   = "audio_discarded_transcript_kept"
	audioAndTranscriptDiscarded    = "audio_and_transcript_discarded"
	choiceKeep, choiceErase        = "keep", "erase"
	everythingOfTranscripts        = `SELECT (SELECT count(*) FROM transcripts) + (SELECT count(*) FROM transcript_turns) + (SELECT count(*) FROM transcript_corrections) + (SELECT count(*) FROM transcript_voice_names)`
	discardableField, refusedField = `"can_discard_audio":true`, `"can_discard_audio"`
)

func (s transcriptSetting) discardChoosing(session, choice string) apiResponse {
	url := organizationURL + s.m.organization + meetingsPath + "/" + s.meeting + discardAudioPath
	return s.m.h.request(http.MethodPost, url, session, `{"transcript":"`+choice+`"}`)
}

func (s transcriptSetting) readMeetingAs(session string) string {
	return string(s.m.h.request(http.MethodGet, organizationURL+s.m.organization+meetingsPath+"/"+s.meeting, session, "").body)
}

func TestAcceptanceKeepingTheTranscriptErasesOnlyTheAudioAndTheTextStaysReadableAndCorrectable(t *testing.T) {
	s := newVoicesSetting(t)

	undecided := s.discard()
	untouched := len(s.storedFiles(t))
	kept := s.discardChoosing(s.collaborator.session, choiceKeep)

	if undecided.status != http.StatusConflict || undecided.errorCode(t) != "transcript_choice_required" || untouched == 0 {
		t.Errorf("undecided: %d %s, %d files", undecided.status, undecided.body, untouched)
	}
	if view := viewOf(t, kept); kept.status != http.StatusOK || view.AudioState == nil || *view.AudioState != "discarded" || len(s.storedFiles(t)) != 0 {
		t.Fatalf("kept: %d %s, %d files", kept.status, kept.body, len(s.storedFiles(t)))
	}
	corrected := s.correctTurn(s.manager.session, "2", 0, "Olá.")
	if seen := s.transcriptAs(t, s.reader.session); corrected.status != http.StatusOK || seen.Status != "ready" || seen.Entries[1].Turn.Text != "Olá." {
		t.Errorf("corrected %d, a reader sees %+v", corrected.status, seen)
	}
	if s.records(t, s.meeting, audioDiscardedTranscriptKept) != 1 || s.records(t, s.meeting, audioDiscarded) != 0 || s.records(t, s.meeting, audioAndTranscriptDiscarded) != 0 {
		t.Error("the Audit Records do not name the choice")
	}
}

func TestAcceptanceErasingTheTranscriptLeavesNothingOfIt(t *testing.T) {
	s := newVoicesSetting(t)
	if named, corrected := s.nameVoice(s.manager.session, "A", "Ana"), s.correctTurn(s.manager.session, "2", 0, "Olá."); named.status != http.StatusOK || corrected.status != http.StatusOK {
		t.Fatalf("named %d, corrected %d", named.status, corrected.status)
	}

	erased := s.discardChoosing(s.collaborator.session, choiceErase)

	var left int
	if err := s.m.h.pool.QueryRow(t.Context(), everythingOfTranscripts).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d rows are left (%v)", left, err)
	}
	if got := s.transcriptAs(t, s.reader.session); erased.status != http.StatusOK || got.Status != "unavailable" || len(got.Entries) != 0 || len(got.Voices) != 0 {
		t.Errorf("erased %d %s, a reader sees %+v", erased.status, erased.body, got)
	}
	if s.records(t, s.meeting, audioAndTranscriptDiscarded) != 1 || s.records(t, s.meeting, audioDiscardedTranscriptKept) != 0 {
		t.Error("the Audit Records do not name the choice")
	}
}

func TestAcceptanceOnlyTheOrganizerIsOfferedTheDiscardAndAnUnknownChoiceErasesNothing(t *testing.T) {
	s := newVoicesSetting(t)

	unknown := s.discardChoosing(s.collaborator.session, "both")
	denied := s.discardChoosing(s.manager.session, choiceErase)

	if unknown.status != http.StatusBadRequest || unknown.errorCode(t) != "invalid_transcript_choice" {
		t.Errorf("unknown: %d %s", unknown.status, unknown.body)
	}
	if denied.status != http.StatusForbidden || denied.errorCode(t) != discardAudioDenied || s.transcriptAs(t, s.reader.session).Status != "ready" {
		t.Errorf("manager: %d %s", denied.status, denied.body)
	}
	organizer, reader := s.readMeetingAs(s.collaborator.session), s.readMeetingAs(s.reader.session)
	if !json.Valid([]byte(reader)) || !strings.Contains(organizer, discardableField) || strings.Contains(reader, refusedField) {
		t.Errorf("the organizer reads %s, a reader reads %s", organizer, reader)
	}
	if res := s.discardChoosing(s.collaborator.session, choiceKeep); res.status != http.StatusOK || strings.Contains(s.readMeetingAs(s.collaborator.session), refusedField) {
		t.Errorf("after the discard: %d, the organizer reads %s", res.status, s.readMeetingAs(s.collaborator.session))
	}
}

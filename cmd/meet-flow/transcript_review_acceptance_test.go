package main

import (
	"fmt"
	"net/http"
	"testing"
)

func (s transcriptSetting) review(session string, revision int) apiResponse {
	url := organizationURL + s.m.organization + meetingsPath + "/" + s.meeting + transcriptPath + "/review"
	return s.m.h.request(http.MethodPost, url, session, fmt.Sprintf(`{"revision":%d}`, revision))
}

func TestAcceptanceEveryReaderSeesWhoReviewedTheTranscriptUntilSomethingChanges(t *testing.T) {
	s := newVoicesSetting(t)

	reviewed := s.review(s.collaborator.session, 0)
	seen := s.transcriptAs(t, s.reader.session)

	if reviewed.status != http.StatusOK || seen.Review == nil || seen.Review.By == "" || seen.Review.At.IsZero() || seen.NeedsNewReview {
		t.Fatalf("reviewed %d %s, a reader sees %+v", reviewed.status, reviewed.body, seen.Review)
	}
	for name, change := range map[string]func() apiResponse{
		"text":       func() apiResponse { return s.correctTurn(s.manager.session, "2", 0, "Olá.") },
		"voice name": func() apiResponse { return s.nameVoice(s.manager.session, "A", "Ana") },
	} {
		before := s.transcriptAs(t, s.reader.session)
		if res := change(); res.status != http.StatusOK {
			t.Fatalf("%s: %d %s", name, res.status, res.body)
		}
		after := s.transcriptAs(t, s.reader.session)
		if after.Review != nil || !after.NeedsNewReview || after.Revision != before.Revision+1 {
			t.Errorf("%s: a reader sees %+v", name, after)
		}
		if res := s.review(s.collaborator.session, before.Revision); res.status != http.StatusConflict || res.errorCode(t) != "transcript_changed" {
			t.Errorf("%s: outdated review %d %s", name, res.status, res.body)
		}
		if res := s.review(s.collaborator.session, after.Revision); res.status != http.StatusOK {
			t.Errorf("%s: new review %d %s", name, res.status, res.body)
		}
	}
	if got := s.records(t, s.meeting, "transcript_reviewed"); got != 3 {
		t.Errorf("%d Audit Records", got)
	}
}

func TestAcceptanceOnlyWhoMayEditTheMeetingReviewsItsTranscript(t *testing.T) {
	s := newVoicesSetting(t)
	for name, c := range map[string]struct {
		session, code string
		status        int
	}{
		"reader": {s.reader.session, "edit_denied", http.StatusForbidden}, "auditor": {s.auditor.session, "edit_denied", http.StatusForbidden},
		"other Department": {s.outsider.session, meetingNotFound, http.StatusNotFound},
	} {
		if res := s.review(c.session, 0); res.status != c.status || res.errorCode(t) != c.code {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if res := s.review("", 0); res.status != http.StatusUnauthorized {
		t.Errorf("unauthenticated: %d", res.status)
	}
	if s.transcriptAs(t, s.reader.session).Review != nil || s.records(t, s.meeting, "transcript_reviewed") != 0 {
		t.Error("a refused review was stored")
	}
}

func TestAcceptanceATranscriptThatIsNotReadyIsNotReviewed(t *testing.T) {
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)

	if res := s.review(s.manager.session, 0); res.status != http.StatusConflict || res.errorCode(t) != "transcript_not_ready" {
		t.Errorf("%d %s", res.status, res.body)
	}
}

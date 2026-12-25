package main

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
)

const (
	audioSegmentsPath  = "/audio/segments/"
	audioExpiredCode   = "audio_expired"
	audioDiscardedCode = "audio_discarded"
	meetingNotRecoded  = "meeting_not_recorded"
	segmentNotFound    = "segment_not_found"
)

func (m *member) listen(session, meeting, segment string) apiResponse {
	return m.h.request(http.MethodGet, organizationURL+m.organization+meetingsPath+"/"+meeting+audioSegmentsPath+segment, session, "")
}

func (s audioSetting) recordTwoSegments(t *testing.T) {
	t.Helper()
	s.sendAll(t, s.chunkAt(1, 2, 5000, "-second-"), s.chunkAt(1, 1, 0, "first"), s.chunkAt(1, 3, 10000, "-third"), s.chunkAt(2, 1, 40000, "other segment"))
	if res := s.finish(finishBody(declaredSegment{1, 3, 15000}, declaredSegment{2, 1, 50000})); res.status != http.StatusOK {
		t.Fatalf("finish: %d %s", res.status, res.body)
	}
}

func TestAcceptanceEveryoneWhoMayReadTheMeetingListensToASegmentAsItsChunksJoinedInOrder(t *testing.T) {
	s := newAudioSetting(t)
	s.recordTwoSegments(t)

	for name, session := range map[string]string{
		"organizer": s.collaborator.session, "manager": s.manager.session, "reader": s.reader.session, "auditor": s.auditor.session,
	} {
		first := s.m.listen(session, s.meeting, "1")
		second := s.m.listen(session, s.meeting, "2")

		if first.status != http.StatusOK || string(first.body) != "first-second--third" ||
			first.header.Get("Content-Type") != "audio/webm" || first.header.Get("Content-Length") != strconv.Itoa(len("first-second--third")) {
			t.Errorf("%s hears %d %q as %q, length %q", name, first.status, first.body, first.header.Get("Content-Type"), first.header.Get("Content-Length"))
		}
		if second.status != http.StatusOK || string(second.body) != "other segment" {
			t.Errorf("%s hears the second segment as %d %q", name, second.status, second.body)
		}
		if first.header.Get("Cache-Control") != "private, no-store" || first.header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: audio may be cached or sniffed: %v", name, first.header)
		}
	}
}

func TestAcceptanceWhoeverMayNotReadTheMeetingGetsTheAnswerForAMeetingThatDoesNotExist(t *testing.T) {
	s := newAudioSetting(t)
	s.recordTwoSegments(t)
	missing := s.m.listen(s.manager.session, "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c", "1")
	if res := s.m.h.pool.QueryRow(t.Context(), `UPDATE meetings SET confidential = true WHERE id = $1 RETURNING 1`, s.meeting); res.Scan(new(int)) != nil {
		t.Fatalf("make confidential")
	}
	colleague := s.m.personIn(t, "colega@exemplo.example", s.health, "collaborator")

	for name, session := range map[string]string{
		"unrelated collaborator": colleague.session, "department reader": s.reader.session, "auditor": s.auditor.session,
		"admin without assignment": s.admin, "other Department": s.outsider.session,
	} {
		for _, segment := range []string{"1", "99", "abc", "..%2F..%2Fetc%2Fpasswd"} {
			res := s.m.listen(session, s.meeting, segment)

			if res.status != http.StatusNotFound || res.errorCode(t) != meetingNotFound || string(res.body) != string(missing.body) {
				t.Errorf("%s asking for segment %s: %d %s, want the answer for a meeting that does not exist: %s", name, segment, res.status, res.body, missing.body)
			}
		}
	}
	if heard := s.m.listen(s.manager.session, s.meeting, "1"); heard.status != http.StatusOK {
		t.Fatalf("a Department Manager reads a Confidential Meeting: %d %s", heard.status, heard.body)
	}
	if unauthenticated := s.m.listen("", s.meeting, "1"); unauthenticated.status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated: %d %s", unauthenticated.status, unauthenticated.body)
	}
}

func TestAcceptanceExpiredOrDiscardedAudioIsAnsweredWithItsStateAndNeverWithBytes(t *testing.T) {
	for state, code := range map[string]string{"expired": audioExpiredCode, "discarded": audioDiscardedCode} {
		t.Run(state, func(t *testing.T) {
			s := newAudioSetting(t)
			s.recordTwoSegments(t)
			tag, err := s.m.h.pool.Exec(t.Context(), `UPDATE meetings SET audio_state = $2 WHERE id = $1`, s.meeting, state)
			requireExecuted(t, tag.RowsAffected(), err)

			res := s.m.listen(s.collaborator.session, s.meeting, "1")

			if res.status != http.StatusGone || res.errorCode(t) != code || strings.Contains(string(res.body), "first") || strings.HasPrefix(res.header.Get("Content-Type"), "audio/") {
				t.Errorf("%d %s as %q", res.status, res.body, res.header.Get("Content-Type"))
			}
			if len(s.storedFiles(t)) != 4 {
				t.Fatalf("the files must still be on disk for this test to prove anything, found %d", len(s.storedFiles(t)))
			}
		})
	}
}

func TestAcceptanceAMeetingThatIsNotRecordedHasNoAudioToHearAndTheAnswerNamesItsState(t *testing.T) {
	s := newAudioSetting(t)
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"))
	recording := s.m.listen(s.collaborator.session, s.meeting, "1")
	s.finish(finishBody(declaredSegment{1, 2, 10000}))
	uploading := s.m.listen(s.collaborator.session, s.meeting, "1")

	for name, res := range map[string]apiResponse{"recording": recording, "uploading": uploading} {
		if res.status != http.StatusConflict || res.errorCode(t) != meetingNotRecoded || !strings.Contains(string(res.body), name) || strings.Contains(string(res.body), "audio/") {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
}

func TestAcceptanceASegmentTheRecordingDoesNotHoldIsNotFound(t *testing.T) {
	s := newAudioSetting(t)
	s.recordTwoSegments(t)

	for _, segment := range []string{"3", "0", "-1", "abc", "1.5", "99999999999999999999"} {
		res := s.m.listen(s.collaborator.session, s.meeting, segment)

		if res.status != http.StatusNotFound || res.errorCode(t) != segmentNotFound {
			t.Errorf("segment %s: %d %s", segment, res.status, res.body)
		}
	}
}

func TestAcceptanceAStoredFileSwappedForAnotherChunksFileIsNeverHeard(t *testing.T) {
	s := newAudioSetting(t)
	s.recordTwoSegments(t)
	var first, second string
	for path, content := range s.storedFiles(t) {
		switch {
		case strings.HasSuffix(path, "/1-1.chunk"):
			first = path
		case strings.HasSuffix(path, "/2-1.chunk"):
			second = path
		}
		_ = content
	}
	swapped, err := os.ReadFile(second)
	if err != nil || os.WriteFile(first, swapped, 0o600) != nil {
		t.Fatalf("swap files: %v", err)
	}

	res := s.m.listen(s.collaborator.session, s.meeting, "1")

	if res.status != http.StatusInternalServerError || strings.Contains(string(res.body), "other segment") || strings.Contains(string(res.body), "first") {
		t.Fatalf("heard %d %q", res.status, res.body)
	}
}

func requireExecuted(t *testing.T, rows int64, err error) {
	t.Helper()
	if err != nil || rows != 1 {
		t.Fatalf("update rows %d, error %v", rows, err)
	}
}

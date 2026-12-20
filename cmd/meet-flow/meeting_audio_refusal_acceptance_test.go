package main

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func TestAcceptanceOnlyAacInMp4AndOpusInWebmAreAcceptedAndTheErrorStatesTheLimits(t *testing.T) {
	s := newAudioSetting(t)
	for number, contentType := range map[int]string{1: "audio/mp4", 2: "audio/webm", 3: "audio/mp4; codecs=mp4a.40.2"} {
		c := s.chunk(1, number, "audio")
		c.contentType = contentType
		if res := s.send(c); res.status != http.StatusCreated {
			t.Errorf("%s: %d %s", contentType, res.status, res.body)
		}
	}
	for _, contentType := range []string{"audio/ogg", "audio/mpeg", "video/mp4", "application/octet-stream", ""} {
		c := s.chunk(1, 10, "audio")
		c.contentType = contentType
		res := s.send(c)
		if res.status != http.StatusUnsupportedMediaType || res.errorCode(t) != unsupportedFormat ||
			!strings.Contains(string(res.body), "audio/mp4") || !strings.Contains(string(res.body), "audio/webm") {
			t.Errorf("%q: %d %s", contentType, res.status, res.body)
		}
	}
	tooBig := s.send(s.chunk(1, 11, strings.Repeat("a", meetings.MaxChunkBytes+1)))
	atLimit := s.send(s.chunk(1, 12, strings.Repeat("a", meetings.MaxChunkBytes)))
	if tooBig.status != http.StatusRequestEntityTooLarge || tooBig.errorCode(t) != chunkTooLarge || !strings.Contains(string(tooBig.body), "5 MB") ||
		atLimit.status != http.StatusCreated {
		t.Fatalf("too big %d %s, at the limit %d", tooBig.status, tooBig.body, atLimit.status)
	}
	if s.rows(t) != 4 {
		t.Fatalf("rows %d", s.rows(t))
	}
}

func TestAcceptanceAChunkPlacedAtOrAfterTheRecordingLimitOrWithABadIdentityIsRefusedWithTheRuleStated(t *testing.T) {
	s := newAudioSetting(t)
	late := s.chunk(1, 1, "audio")
	late.offsetMillis = strconv.FormatInt(meetings.RecordingLimit.Milliseconds(), 10)
	cases := map[string]chunk{
		"at the limit":     late,
		"segment zero":     s.chunk(0, 1, "audio"),
		"number zero":      s.chunk(1, 0, "audio"),
		"number too large": s.chunk(1, meetings.MaxChunkNumber+1, "audio"),
		"no position":      withOffset(s.chunk(1, 2, "audio"), ""),
		"position as text": withOffset(s.chunk(1, 3, "audio"), "soon"),
		"empty audio":      s.chunk(1, 4, ""),
	}
	for name, c := range cases {
		res := s.send(c)
		if res.status < http.StatusBadRequest || res.status >= http.StatusInternalServerError || !strings.Contains(string(res.body), `"message"`) {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if res := s.send(late); res.errorCode(t) != "recording_time_limit_reached" || !strings.Contains(string(res.body), "90 minutes") {
		t.Errorf("at the limit: %s", res.body)
	}
	if res := s.send(s.chunk(0, 1, "audio")); res.errorCode(t) != invalidChunk {
		t.Errorf("segment zero: %s", res.body)
	}
	if s.rows(t) != 0 || len(s.storedFiles(t)) != 0 {
		t.Fatalf("rows %d, files %d", s.rows(t), len(s.storedFiles(t)))
	}
}

func TestAcceptanceAChunkWhoseSegmentOrNumberIsNotANumberIsRefusedAsInvalidBeforeAnythingElseIsChecked(t *testing.T) {
	s := newAudioSetting(t)
	badSegment := s.chunk(1, 1, "audio")
	badSegment.segmentText, badSegment.secret = "first", "not-the-device-secret"
	badNumber := s.chunk(1, 1, "audio")
	badNumber.numberText, badNumber.secret = "first", "not-the-device-secret"

	for name, c := range map[string]chunk{"segment": badSegment, "number": badNumber} {
		if res := s.send(c); res.status != http.StatusBadRequest || res.errorCode(t) != invalidChunk {
			t.Errorf("%s as text: %d %s", name, res.status, res.body)
		}
	}
}

func withOffset(c chunk, offset string) chunk {
	c.offsetMillis = offset
	return c
}

func TestAcceptanceChunksFromAnyOtherDeviceAreRefusedWithAMessageThatTheRecordingContinuesElsewhere(t *testing.T) {
	s := newAudioSetting(t)

	other := s.chunk(1, 1, "audio")
	other.secret = "a-secret-that-is-not-the-one-of-the-device"
	none := s.chunk(1, 2, "audio")
	none.secret = ""

	for name, c := range map[string]chunk{"another device": other, "no secret": none} {
		res := s.send(c)
		if res.status != http.StatusForbidden || res.errorCode(t) != notRecordingDevice || !strings.Contains(string(res.body), "another device") {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if s.rows(t) != 0 || len(s.storedFiles(t)) != 0 {
		t.Fatalf("rows %d, files %d", s.rows(t), len(s.storedFiles(t)))
	}
}

func TestAcceptanceAnotherSessionOfTheSameOrganizationCannotAddAudioEvenWithTheDeviceSecret(t *testing.T) {
	s := newAudioSetting(t)
	c := s.chunk(1, 1, "audio")
	missing := s.m.readMeeting(s.admin, "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c")

	for name, session := range map[string]string{"manager": s.manager.session, "reader": s.reader.session, "auditor": s.auditor.session} {
		if res := c.send(s.m, session, s.meeting); res.status != http.StatusForbidden || res.errorCode(t) != sendAudioDenied {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	for name, session := range map[string]string{"admin without assignment": s.admin, "other Department": s.outsider.session} {
		if res := c.send(s.m, session, s.meeting); res.status != http.StatusNotFound || string(res.body) != string(missing.body) {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	if res := c.send(s.m, "", s.meeting); res.status != http.StatusUnauthorized {
		t.Errorf("anonymous: %d %s", res.status, res.body)
	}
	if s.rows(t) != 0 {
		t.Fatalf("rows %d", s.rows(t))
	}
}

func TestAcceptanceAnotherOrganizationCannotSendAudioEvenByAlteringIdentifiers(t *testing.T) {
	s := newAudioSetting(t)
	other := s.m.joinAnotherOrganization(t, "Câmara de Exemplo")
	if res := s.m.choose(s.admin, other); res.status != http.StatusOK {
		t.Fatalf("choose: %d %s", res.status, res.body)
	}
	foreign := &member{h: s.m.h, organization: other}

	inOther := s.chunk(1, 1, "audio").send(foreign, s.admin, s.meeting)
	inFirst := s.chunk(1, 2, "audio").send(s.m, s.admin, s.meeting)

	if inOther.status != http.StatusNotFound || inOther.errorCode(t) != meetingNotFound ||
		inFirst.status != http.StatusNotFound || inFirst.errorCode(t) != organizationMissing {
		t.Fatalf("own Organization, foreign meeting: %d %s; foreign Organization: %d %s", inOther.status, inOther.body, inFirst.status, inFirst.body)
	}
	if s.rows(t) != 0 || len(s.storedFiles(t)) != 0 {
		t.Fatalf("rows %d, files %d", s.rows(t), len(s.storedFiles(t)))
	}
}

func TestAcceptanceIdentifiersThatAreNotTheOnesTheServerGeneratesNeverReachTheDisk(t *testing.T) {
	s := newAudioSetting(t)
	c := s.chunk(1, 1, "audio")
	for _, meeting := range []string{"..", "%2e%2e", "..%2f..%2fetc", "not-a-uuid", strings.ToUpper(s.meeting)} {
		if res := c.send(s.m, s.collaborator.session, meeting); res.status != http.StatusNotFound {
			t.Errorf("meeting %q: %d %s", meeting, res.status, res.body)
		}
	}
	path := organizationURL + s.m.organization + meetingsPath + "/" + s.meeting + "/audio/segments/%2e%2e/chunks/1"
	if res := s.m.h.request(http.MethodPut, path, s.collaborator.session, "x"); res.status < http.StatusBadRequest || res.status >= http.StatusInternalServerError {
		t.Errorf("segment %q: %d %s", "..", res.status, res.body)
	}
	if len(s.storedFiles(t)) != 0 {
		t.Fatalf("files %v", s.storedFiles(t))
	}
}

func TestAcceptanceAPausedRecordingStillTakesLateChunksAndAMeetingThatIsNotRecordingTakesNone(t *testing.T) {
	s := newAudioSetting(t)
	s.m.pauseRecording(s.collaborator.session, s.meeting)
	scheduled := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")

	paused := s.send(s.chunk(1, 1, "late audio"))
	notStarted := s.chunk(1, 1, "audio").send(s.m, s.collaborator.session, scheduled)

	if paused.status != http.StatusCreated {
		t.Fatalf("paused: %d %s", paused.status, paused.body)
	}
	if notStarted.status != http.StatusConflict || notStarted.errorCode(t) != notAcceptingAudio || !strings.Contains(string(notStarted.body), "scheduled") {
		t.Fatalf("scheduled: %d %s", notStarted.status, notStarted.body)
	}
}

func TestAcceptanceAMembershipSendsAtMost120ChunksAMinute(t *testing.T) {
	s := newAudioSetting(t)
	for number := 1; number <= 120; number++ {
		if res := s.send(s.chunk(1, number, "a")); res.status != http.StatusCreated {
			t.Fatalf("chunk %d: %d %s", number, res.status, res.body)
		}
	}

	refused := s.send(s.chunk(1, 121, "a"))
	s.m.h.clock.advance(time.Minute + time.Second)
	allowed := s.send(s.chunk(1, 121, "a"))

	if refused.status != http.StatusTooManyRequests || refused.header.Get("Retry-After") == "" || allowed.status != http.StatusCreated {
		t.Fatalf("refused %d %s, allowed %d %s", refused.status, refused.body, allowed.status, allowed.body)
	}
}

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type chunk struct {
	segment, number int
	offsetMillis    string
	contentType     string
	audio           []byte
	secret          string
	checksum        string
	segmentText     string
	numberText      string
}

func (c chunk) send(m *member, session, meeting string) apiResponse {
	m.h.t.Helper()
	sum := sha256.Sum256(c.audio)
	checksum := c.checksum
	if checksum == "" {
		checksum = hex.EncodeToString(sum[:])
	}
	segment, number := strconv.Itoa(c.segment), strconv.Itoa(c.number)
	if c.segmentText != "" {
		segment = c.segmentText
	}
	if c.numberText != "" {
		number = c.numberText
	}
	path := organizationURL + m.organization + meetingsPath + "/" + meeting + "/audio/segments/" + segment + "/chunks/" + number
	req, err := http.NewRequest(http.MethodPut, m.h.server.URL+path, bytes.NewReader(c.audio))
	if err != nil {
		m.h.t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+session)
	req.Header.Set("Content-Type", c.contentType)
	req.Header.Set("X-Chunk-SHA256", checksum)
	req.Header.Set("X-Chunk-Offset-Ms", c.offsetMillis)
	req.Header.Set("X-Recording-Device-Secret", c.secret)
	return m.h.do(req)
}

type audioSetting struct {
	meetingSetting
	meeting string
	secret  string
	key     []byte
	started time.Time
}

func newAudioSetting(t *testing.T) audioSetting {
	t.Helper()
	return startedAudioSetting(t, newMeetingSetting(t))
}

func startedAudioSetting(t *testing.T, s meetingSetting) audioSetting {
	t.Helper()
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	notice := s.publishOwnNotice(t, "Gravacao")
	startedAt := s.m.h.clock.Now()
	started := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+notice+`"}`)
	if started.status != http.StatusCreated {
		t.Fatalf("start: %d %s", started.status, started.body)
	}
	return audioSetting{meetingSetting: s, meeting: id, secret: started.field(t, "recording_device_secret"), key: s.m.h.audioKey, started: startedAt}
}

func (s audioSetting) chunk(segment, number int, audio string) chunk {
	return chunk{
		segment: segment, number: number, offsetMillis: strconv.Itoa(number * 5000), contentType: "audio/webm;codecs=opus",
		audio: []byte(audio), secret: s.secret,
	}
}

func (s audioSetting) send(c chunk) apiResponse {
	return c.send(s.m, s.collaborator.session, s.meeting)
}

func (s audioSetting) storedFiles(t *testing.T) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(s.m.h.audioDirectory, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, readErr := os.ReadFile(path)
		files[path] = content
		return readErr
	})
	if err != nil {
		t.Fatalf("walk audio: %v", err)
	}
	return files
}

func (s audioSetting) rows(t *testing.T) int {
	t.Helper()
	var count int
	if err := s.m.h.pool.QueryRow(context.Background(), `SELECT count(*) FROM audio_chunks WHERE meeting_id = $1`, s.meeting).Scan(&count); err != nil {
		t.Fatalf("count chunks: %v", err)
	}
	return count
}

func sha256Of(audio string) []byte {
	sum := sha256.Sum256([]byte(audio))
	return sum[:]
}

func (h *harness) dropConnectionDuringUpload(m *member, session, meeting string, c chunk) {
	h.t.Helper()
	conn, err := net.Dial("tcp", strings.TrimPrefix(h.server.URL, "http://"))
	if err != nil {
		h.t.Fatalf("dial: %v", err)
	}
	path := organizationURL + m.organization + meetingsPath + "/" + meeting + "/audio/segments/" + strconv.Itoa(c.segment) +
		"/chunks/" + strconv.Itoa(c.number)
	head := fmt.Sprintf("PUT %s HTTP/1.1\r\nHost: meet\r\nAuthorization: Bearer %s\r\nContent-Type: %s\r\nContent-Length: %d\r\n"+
		"X-Chunk-SHA256: %s\r\nX-Chunk-Offset-Ms: %s\r\nX-Recording-Device-Secret: %s\r\n\r\n",
		path, session, c.contentType, len(c.audio), hex.EncodeToString(sha256Of(string(c.audio))), c.offsetMillis, c.secret)
	if _, err := conn.Write(append([]byte(head), c.audio[:len(c.audio)/2]...)); err != nil {
		h.t.Fatalf("write: %v", err)
	}
	if err := conn.Close(); err != nil {
		h.t.Fatalf("close: %v", err)
	}
}

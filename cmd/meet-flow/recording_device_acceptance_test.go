package main

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
)

const selectDeviceHash = `SELECT secret_hash FROM recording_devices WHERE meeting_id = $1`

func TestAcceptanceStartingRecordingReturnsTheRecordingDeviceSecretOnceAndTheDatabaseKeepsOnlyItsHash(t *testing.T) {
	s := newMeetingSetting(t)
	id := s.m.createMeeting(s.collaborator.session, s.health, planningMeeting).field(t, "id")
	notice := s.publishOwnNotice(t, "Gravacao")

	started := s.m.startRecording(s.collaborator.session, id, `{"notice_id":"`+notice+`"}`)

	secret := started.field(t, "recording_device_secret")
	var hash []byte
	if err := s.m.h.pool.QueryRow(context.Background(), selectDeviceHash, id).Scan(&hash); err != nil {
		t.Fatalf("read device: %v", err)
	}
	if started.status != http.StatusCreated || len(secret) < 43 || len(hash) != 32 || bytes.Contains(hash, []byte(secret)) {
		t.Fatalf("start: %d %s, hash %x", started.status, started.body, hash)
	}
	if read := s.m.readMeeting(s.collaborator.session, id); strings.Contains(string(read.body), secret) {
		t.Fatalf("the meeting shows the device secret: %s", read.body)
	}
}

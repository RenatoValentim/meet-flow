package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	audioExpired     = "audio_expired"
	selectAudioState = `SELECT audio_state FROM meetings WHERE id = $1`
)

type expiryView struct {
	Status         string  `json:"status"`
	AudioState     *string `json:"audio_state"`
	AudioExpiresAt *string `json:"audio_expires_at"`
}

func (s audioSetting) expiryView(t *testing.T, session string) expiryView {
	t.Helper()
	res := s.m.readMeeting(session, s.meeting)
	var view expiryView
	if err := json.Unmarshal(res.body, &view); err != nil || res.status != http.StatusOK {
		t.Fatalf("read: %d %s (%v)", res.status, res.body, err)
	}
	return view
}

func (s audioSetting) freshSession(t *testing.T, membership string) string {
	t.Helper()
	var user string
	if err := s.m.h.pool.QueryRow(t.Context(), `SELECT user_id::text FROM memberships WHERE id = $1`, membership).Scan(&user); err != nil {
		t.Fatalf("read user: %v", err)
	}
	return s.m.sessionFor(t, user)
}

func (s audioSetting) recordTwoChunks(t *testing.T) {
	t.Helper()
	s.sendAll(t, s.chunkAt(1, 1, 0, "a"), s.chunkAt(1, 2, 5000, "b"))
	if finished := s.finish(finishBody(declaredSegment{1, 2, 10000})); viewOf(t, finished).Status != "recorded" {
		t.Fatalf("finish: %d %s", finished.status, finished.body)
	}
}

func TestAcceptanceReadingARecordedMeetingShowsWhenItsAudioExpires(t *testing.T) {
	s := newAudioSetting(t)
	recordedAt := s.m.h.clock.Now()
	s.recordTwoChunks(t)

	for name, session := range map[string]string{"collaborator": s.collaborator.session, "reader": s.reader.session, "auditor": s.auditor.session} {
		view := s.expiryView(t, session)
		want := recordedAt.Add(meetings.AudioRetention).Format(time.RFC3339)
		got := "none"
		if view.AudioExpiresAt != nil {
			got = *view.AudioExpiresAt
		}
		if got != want {
			t.Errorf("%s sees expiry %s, want %s", name, got, want)
		}
	}
}

func TestAcceptanceAudioIsDeletedThirtyDaysAfterTheMeetingIsRecordedWithNobodyUsingThePlatform(t *testing.T) {
	s := newAudioSetting(t)
	s.recordTwoChunks(t)
	s.m.h.clock.advance(meetings.AudioRetention - time.Second)
	early := s.m.h.expireAudio(t)
	stillThere := len(s.storedFiles(t))
	earlyView := s.expiryView(t, s.freshSession(t, s.collaborator.membership))
	s.m.h.clock.advance(time.Second)

	due := s.m.h.expireAudio(t)
	again := s.m.h.expireAudio(t)

	if early.Expired != 0 || stillThere != 2 || earlyView.AudioState == nil || *earlyView.AudioState != "available" {
		t.Fatalf("expired %d a second early, %d files left, meeting %+v", early.Expired, stillThere, earlyView)
	}
	view := s.expiryView(t, s.freshSession(t, s.collaborator.membership))
	if due.Expired != 1 || again.Expired != 0 || len(s.storedFiles(t)) != 0 {
		t.Fatalf("expired %d then %d, %d files left", due.Expired, again.Expired, len(s.storedFiles(t)))
	}
	if view.Status != "recorded" || view.AudioState == nil || *view.AudioState != "expired" || view.AudioExpiresAt != nil {
		t.Fatalf("meeting after expiry %+v", view)
	}
}

func TestAcceptanceExpiryLeavesOneAuditRecordWithIdentifiersOnly(t *testing.T) {
	s := newAudioSetting(t)
	s.recordTwoChunks(t)
	s.m.h.clock.advance(meetings.AudioRetention)

	s.m.h.expireAudio(t)
	s.m.h.expireAudio(t)

	s.auditor.session = s.freshSession(t, s.auditor.membership)
	res := s.auditRecordsBody(t)
	var expired []auditRecordView
	for _, record := range auditRecords(t, res) {
		if record.Action == audioExpired {
			expired = append(expired, record)
		}
	}
	if len(expired) != 1 || expired[0].ActorID != "" || !expired[0].OccurredAt.Equal(s.m.h.clock.Now()) ||
		expired[0].OrganizationID != s.m.organization || s.records(t, s.meeting, audioExpired) != 1 {
		t.Fatalf("expiry records %+v", expired)
	}
	if !strings.Contains(string(res.body), s.meeting) {
		t.Errorf("the record does not name the meeting: %s", res.body)
	}
	for _, content := range []string{"Planejamento", "Gravacao"} {
		if strings.Contains(string(res.body), content) {
			t.Errorf("content %q leaked into the Audit Records: %s", content, res.body)
		}
	}
}

func TestFunctionalServeExpiresDueAudioByItselfAndStopsCleanly(t *testing.T) {
	s := newAudioSetting(t)
	s.recordTwoChunks(t)
	if _, err := s.m.h.pool.Exec(t.Context(), `UPDATE meetings SET recorded_at = now() - interval '31 days' WHERE id = $1`, s.meeting); err != nil {
		t.Fatalf("age the recording: %v", err)
	}
	h := s.m.h
	h.env[envListenAddress] = "127.0.0.1:0"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	exit := make(chan int, 1)
	go func() {
		exit <- run(ctx, invocation{args: []string{commandServe}, stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, getenv: h.getenv})
	}()

	deadline := time.Now().Add(15 * time.Second)
	state := ""
	for state != "expired" && time.Now().Before(deadline) {
		if err := h.pool.QueryRow(ctx, selectAudioState, s.meeting).Scan(&state); err != nil {
			t.Fatalf("read audio state: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	files := len(s.storedFiles(t))
	cancel()

	if state != "expired" || files != 0 {
		t.Fatalf("audio state %q with %d files left, nobody asked for anything", state, files)
	}
	select {
	case code := <-exit:
		if code != exitOK {
			t.Errorf("exit code %d", code)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("serve did not stop")
	}
}

package main

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"
)

func TestFunctionalServeTranscribesByItselfWithTheSimulatedServiceAndStopsCleanly(t *testing.T) {
	s := newTranscriptSetting(t)
	s.recordTwoSegments(t)
	h := s.m.h
	tag, err := h.pool.Exec(t.Context(), `UPDATE meetings SET recorded_at = now() WHERE id = $1`, s.meeting)
	requireExecuted(t, tag.RowsAffected(), err)
	h.env[envListenAddress] = "127.0.0.1:0"
	h.env[envTranscriptionService] = string(serviceSimulated)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	exit := make(chan int, 1)
	go func() {
		exit <- run(ctx, invocation{args: []string{commandServe}, stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, getenv: h.getenv})
	}()

	deadline := time.Now().Add(15 * time.Second)
	for s.transcript(t).Status == "in_progress" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	got := s.transcript(t)
	cancel()

	if got.Status != "ready" || len(got.Entries) < 3 || !strings.Contains(got.Entries[0].Turn.Text, "simulada") {
		t.Fatalf("transcript %+v", got)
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

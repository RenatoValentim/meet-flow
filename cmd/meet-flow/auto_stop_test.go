package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type countingStopper struct {
	runs atomic.Int32
	err  error
}

func (c *countingStopper) StopOverdue(context.Context) (int, error) {
	c.runs.Add(1)
	return 0, c.err
}

func TestFunctionalTheAutomaticStopRunsRepeatedlyAndLogsEachFailureWithoutStopping(t *testing.T) {
	var logs syncBuffer
	stopper := &countingStopper{err: errors.New("database down")}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		runAutoStop(ctx, stopper, time.Millisecond, slog.New(slog.NewTextHandler(&logs, nil)))
		close(done)
	}()

	deadline := time.After(5 * time.Second)
	for stopper.runs.Load() < 3 {
		select {
		case <-deadline:
			t.Fatalf("only %d runs", stopper.runs.Load())
		case <-time.After(time.Millisecond):
		}
	}
	cancel()
	<-done

	if !strings.Contains(logs.String(), "database down") || bytes.Count([]byte(logs.String()), []byte("automatic stop")) < 3 {
		t.Fatalf("logs %q", logs.String())
	}
}

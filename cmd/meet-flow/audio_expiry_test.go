package main

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/logging"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

type scriptedExpirer struct {
	mu      sync.Mutex
	runs    int
	results []expiryRun
	reached chan int
}

type expiryRun struct {
	result meetings.ExpiryResult
	err    error
}

func (e *scriptedExpirer) ExpireAudio(context.Context) (meetings.ExpiryResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	run := expiryRun{}
	if e.runs < len(e.results) {
		run = e.results[e.runs]
	}
	e.runs++
	e.reached <- e.runs
	return run.result, run.err
}

func runExpiryUntil(t *testing.T, expirer *scriptedExpirer, runs int) string {
	t.Helper()
	logs := &syncBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		runAudioExpiry(ctx, expirer, time.Millisecond, slog.New(logging.NewHandler(logs)))
		close(stopped)
	}()
	deadline := time.After(10 * time.Second)
	for reached := 0; reached < runs; {
		select {
		case reached = <-expirer.reached:
		case <-deadline:
			t.Fatalf("only %d runs happened", reached)
		}
	}
	cancel()
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("expiry did not stop with its context")
	}
	return logs.String()
}

func TestComponentAudioExpiryRunsAgainAndAgainUntilStopped(t *testing.T) {
	expirer := &scriptedExpirer{reached: make(chan int, 1000)}

	runExpiryUntil(t, expirer, 3)

	if expirer.runs < 3 {
		t.Fatalf("%d runs", expirer.runs)
	}
}

func TestComponentEveryExpiryFailureIsLoggedWithIdentifiersAndTheNextRunStillHappens(t *testing.T) {
	expirer := &scriptedExpirer{reached: make(chan int, 1000), results: []expiryRun{
		{result: meetings.ExpiryResult{Failures: []meetings.ExpiryFailure{
			{Organization: "org-1", Meeting: "meeting-1", Err: errors.New("disk gone")},
			{Organization: "org-2", Meeting: "meeting-2", Err: errors.New("database down")},
		}}},
		{err: errors.New("cannot list")},
	}}

	logs := runExpiryUntil(t, expirer, 3)

	for _, want := range []string{"meeting-1", "org-1", "disk gone", "meeting-2", "org-2", "database down", "cannot list"} {
		if !strings.Contains(logs, want) {
			t.Errorf("logs do not mention %q: %s", want, logs)
		}
	}
	if got := strings.Count(logs, "level=ERROR") + strings.Count(logs, `"level":"ERROR"`); got < 3 {
		t.Errorf("%d errors logged, want 3: %s", got, logs)
	}
}

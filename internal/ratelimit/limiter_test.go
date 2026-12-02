package ratelimit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
)

type memoryStore struct {
	events []time.Time
	err    error
}

func (m *memoryStore) Recent(_ context.Context, _ ratelimit.Scope, _ string, since time.Time) (ratelimit.Window, error) {
	var window ratelimit.Window
	for _, at := range m.events {
		if at.After(since) {
			if window.Count == 0 || at.Before(window.Oldest) {
				window.Oldest = at
			}
			window.Count++
		}
	}
	return window, m.err
}

func (m *memoryStore) Record(_ context.Context, _ ratelimit.Scope, _ string, at time.Time) error {
	m.events = append(m.events, at)
	return m.err
}

func TestARuleRefusesAtItsLimitAndSaysWhenToRetry(t *testing.T) {
	store := &memoryStore{}
	rule := ratelimit.Rule{Scope: "s", Limit: 2, Window: 10 * time.Minute}
	start := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	for i := range 2 {
		if err := ratelimit.Check(context.Background(), store, rule, "x", start); err != nil {
			t.Fatalf("check %d: %v", i, err)
		}
		if err := ratelimit.Record(context.Background(), store, rule, "x", start.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatalf("record %d: %v", i, err)
		}
	}
	now := start.Add(2 * time.Minute)
	var limited *ratelimit.TooManyError
	if err := ratelimit.Check(context.Background(), store, rule, "x", now); !errors.As(err, &limited) || limited.RetryAfter != 8*time.Minute {
		t.Fatalf("over the limit: %v", err)
	}
	if limited.Error() == "" {
		t.Fatal("the limit has no description")
	}
	if err := ratelimit.Check(context.Background(), store, rule, "x", start.Add(10*time.Minute)); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

func TestAStoreFailureIsReported(t *testing.T) {
	failure := errors.New("down")
	store := &memoryStore{err: failure}
	rule := ratelimit.Rule{Scope: "s", Limit: 1, Window: time.Minute}
	if err := ratelimit.Check(context.Background(), store, rule, "x", time.Now()); !errors.Is(err, failure) {
		t.Errorf("check: %v", err)
	}
	if err := ratelimit.Record(context.Background(), store, rule, "x", time.Now()); !errors.Is(err, failure) {
		t.Errorf("record: %v", err)
	}
}

func TestTheClientTravelsWithTheRequestContext(t *testing.T) {
	if got := ratelimit.ClientOf(context.Background()); got != "" {
		t.Errorf("empty context: %q", got)
	}
	if got := ratelimit.ClientOf(ratelimit.WithClient(context.Background(), "203.0.113.9")); got != "203.0.113.9" {
		t.Errorf("client %q", got)
	}
}

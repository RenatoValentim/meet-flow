// Package ratelimit counts events that survive restarts and refuses work past agreed thresholds.
package ratelimit

import (
	"context"
	"fmt"
	"time"
)

// Scope names what a counted event limits.
type Scope string

// Window summarizes the events of one scope and subject inside a time window.
type Window struct {
	Count  int
	Oldest time.Time
}

// Store keeps counted events.
type Store interface {
	// Recent returns how many events happened after since and when the oldest of them did.
	Recent(ctx context.Context, scope Scope, subject string, since time.Time) (Window, error)
	// Record stores one event.
	Record(ctx context.Context, scope Scope, subject string, at time.Time) error
}

// Rule is a threshold: at most Limit events of Scope per subject within Window.
type Rule struct {
	Scope  Scope
	Limit  int
	Window time.Duration
}

// TooManyError means a limit was reached. RetryAfter says how long to wait.
type TooManyError struct {
	RetryAfter time.Duration
}

// Error describes the limit.
func (e *TooManyError) Error() string {
	return fmt.Sprintf("too many attempts, retry after %s", e.RetryAfter)
}

// Check returns *TooManyError when subject already reached rule at now.
func Check(ctx context.Context, store Store, rule Rule, subject string, now time.Time) error {
	recent, err := store.Recent(ctx, rule.Scope, subject, now.Add(-rule.Window))
	if err != nil {
		return fmt.Errorf("count attempts: %w", err)
	}
	if recent.Count >= rule.Limit {
		return &TooManyError{RetryAfter: recent.Oldest.Add(rule.Window).Sub(now)}
	}
	return nil
}

// Record counts one event of rule for subject at now.
func Record(ctx context.Context, store Store, rule Rule, subject string, now time.Time) error {
	if err := store.Record(ctx, rule.Scope, subject, now); err != nil {
		return fmt.Errorf("record attempt: %w", err)
	}
	return nil
}

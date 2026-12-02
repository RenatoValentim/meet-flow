package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
)

const (
	selectRecentAttempts = `SELECT count(*), min(occurred_at) FROM attempt_events
		WHERE scope = $1 AND subject = $2 AND occurred_at > $3`
	insertAttempt = `INSERT INTO attempt_events (scope, subject, occurred_at) VALUES ($1, $2, $3)`
)

// Recent counts the events of a scope and subject after since and reports the oldest of them.
func (s *Store) Recent(
	ctx context.Context, scope directory.AttemptScope, subject string, since time.Time,
) (directory.AttemptWindow, error) {
	var window directory.AttemptWindow
	var oldest *time.Time
	err := s.pool.QueryRow(ctx, selectRecentAttempts, string(scope), subject, since).Scan(&window.Count, &oldest)
	if err != nil {
		return directory.AttemptWindow{}, fmt.Errorf("count attempts: %w", err)
	}
	if oldest != nil {
		window.Oldest = *oldest
	}
	return window, nil
}

// Record stores one event.
func (s *Store) Record(ctx context.Context, scope directory.AttemptScope, subject string, at time.Time) error {
	if _, err := s.pool.Exec(ctx, insertAttempt, string(scope), subject, at); err != nil {
		return fmt.Errorf("record attempt: %w", err)
	}
	return nil
}

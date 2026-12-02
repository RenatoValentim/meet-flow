package directory_test

import (
	"context"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

type fakeFinder struct {
	byHash map[identity.TokenHash]directory.StoredInvitation
	err    error
}

func (f *fakeFinder) FindInvitation(_ context.Context, hash identity.TokenHash) (directory.StoredInvitation, error) {
	if f.err != nil {
		return directory.StoredInvitation{}, f.err
	}
	invitation, found := f.byHash[hash]
	if !found {
		return directory.StoredInvitation{}, identity.ErrNotFound
	}
	return invitation, nil
}

type attemptEvent struct {
	scope   directory.AttemptScope
	subject string
	at      time.Time
}

type fakeLimiter struct {
	events    []attemptEvent
	recentErr error
	recordErr error
}

func (l *fakeLimiter) Recent(
	_ context.Context, scope directory.AttemptScope, subject string, since time.Time,
) (directory.AttemptWindow, error) {
	var window directory.AttemptWindow
	for _, event := range l.events {
		if event.scope == scope && event.subject == subject && event.at.After(since) {
			if window.Count == 0 || event.at.Before(window.Oldest) {
				window.Oldest = event.at
			}
			window.Count++
		}
	}
	return window, l.recentErr
}

func (l *fakeLimiter) Record(_ context.Context, scope directory.AttemptScope, subject string, at time.Time) error {
	if l.recordErr != nil {
		return l.recordErr
	}
	l.events = append(l.events, attemptEvent{scope, subject, at})
	return nil
}

func (l *fakeLimiter) count(scope directory.AttemptScope, subject string) int {
	total := 0
	for _, event := range l.events {
		if event.scope == scope && event.subject == subject {
			total++
		}
	}
	return total
}

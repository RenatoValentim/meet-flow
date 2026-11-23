package directory

import (
	"context"
	"fmt"
	"time"
)

// AttemptScope names what a counted event limits.
type AttemptScope string

const (
	// ScopeInvitationFailure counts failed Invitation steps by client.
	ScopeInvitationFailure AttemptScope = "invitation_failure"
	// ScopeEmailCodeSend counts email codes sent for one Invitation.
	ScopeEmailCodeSend AttemptScope = "email_code_send"
)

const (
	invitationFailureLimit  = 20
	invitationFailureWindow = time.Hour
)

// AttemptWindow summarizes the events of one scope and subject inside a time window.
type AttemptWindow struct {
	Count  int
	Oldest time.Time
}

// AttemptLimiter keeps counted events that survive restarts.
type AttemptLimiter interface {
	// Recent returns how many events happened after since and when the oldest of them did.
	Recent(ctx context.Context, scope AttemptScope, subject string, since time.Time) (AttemptWindow, error)
	// Record stores one event.
	Record(ctx context.Context, scope AttemptScope, subject string, at time.Time) error
}

// TooManyAttemptsError means a limit was reached. RetryAfter says how long to wait.
type TooManyAttemptsError struct {
	RetryAfter time.Duration
}

// Error describes the limit.
func (e *TooManyAttemptsError) Error() string {
	return fmt.Sprintf("too many attempts, retry after %s", e.RetryAfter)
}

func (s *Service) checkLimit(
	ctx context.Context, scope AttemptScope, subject string, limit int, window time.Duration,
) error {
	now := s.Clock.Now()
	recent, err := s.Limiter.Recent(ctx, scope, subject, now.Add(-window))
	if err != nil {
		return fmt.Errorf("count attempts: %w", err)
	}
	if recent.Count >= limit {
		return &TooManyAttemptsError{RetryAfter: recent.Oldest.Add(window).Sub(now)}
	}
	return nil
}

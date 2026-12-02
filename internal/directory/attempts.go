package directory

import (
	"context"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
)

// AttemptScope names what a counted event limits.
type AttemptScope = ratelimit.Scope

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
type AttemptWindow = ratelimit.Window

// AttemptLimiter keeps counted events that survive restarts.
type AttemptLimiter = ratelimit.Store

// TooManyAttemptsError means a limit was reached. RetryAfter says how long to wait.
type TooManyAttemptsError = ratelimit.TooManyError

func (s *Service) checkLimit(
	ctx context.Context, scope AttemptScope, subject string, limit int, window time.Duration,
) error {
	return ratelimit.Check(ctx, s.Limiter, ratelimit.Rule{Scope: scope, Limit: limit, Window: window}, subject, s.Clock.Now())
}

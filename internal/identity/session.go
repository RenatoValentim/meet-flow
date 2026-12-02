package identity

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// CurrentSession describes the session behind an authenticated request.
type CurrentSession struct {
	UserID             UserID
	ExpiresAt          time.Time
	ActiveOrganization OrganizationID
	SecondFactorAt     time.Time
	CheckedAt          time.Time
}

// SessionStore creates, finds, and ends sessions by the hash of their token.
type SessionStore interface {
	// PromoteLoginAttempt atomically consumes a live attempt and creates a session from it. It
	// reports false when the attempt is gone or expired.
	PromoteLoginAttempt(ctx context.Context, attempt, session TokenHash, now time.Time, started StartedSession) (bool, error)
	// FindActiveSession returns ErrNotFound when no unexpired session has this hash or its User can no
	// longer log in. The active Organization is empty unless the User can still work in it.
	FindActiveSession(ctx context.Context, hash TokenHash, now time.Time) (CurrentSession, error)
	// DeleteActiveSession reports whether an unexpired session with this hash was ended.
	DeleteActiveSession(ctx context.Context, hash TokenHash, now time.Time) (bool, error)
	// SetActiveOrganization reports false unless the unexpired session belongs to user and user can
	// work in organization.
	SetActiveOrganization(
		ctx context.Context, hash TokenHash, user UserID, organization OrganizationID, now time.Time,
	) (bool, error)
}

// StartedSession is what a new session starts with.
type StartedSession struct {
	ExpiresAt          time.Time
	ActiveOrganization OrganizationID
}

// Authenticate returns the session of a bearer token. It returns ErrUnauthenticated when the token
// is malformed, unknown, ended, or expired.
func (s *Service) Authenticate(ctx context.Context, rawToken string) (CurrentSession, error) {
	token, err := ParseToken(rawToken)
	if err != nil {
		return CurrentSession{}, ErrUnauthenticated
	}
	now := s.Clock.Now()
	session, err := s.Sessions.FindActiveSession(ctx, token.Hash(), now)
	if errors.Is(err, ErrNotFound) {
		return CurrentSession{}, ErrUnauthenticated
	}
	if err != nil {
		return CurrentSession{}, fmt.Errorf("find session: %w", err)
	}
	session.CheckedAt = now
	return session, nil
}

// EndSession ends a session immediately. It returns ErrUnauthenticated when the token is malformed,
// unknown, already ended, or expired.
func (s *Service) EndSession(ctx context.Context, rawToken string) error {
	token, err := ParseToken(rawToken)
	if err != nil {
		return ErrUnauthenticated
	}
	ended, err := s.Sessions.DeleteActiveSession(ctx, token.Hash(), s.Clock.Now())
	if err != nil {
		return fmt.Errorf("end session: %w", err)
	}
	if !ended {
		return ErrUnauthenticated
	}
	return nil
}

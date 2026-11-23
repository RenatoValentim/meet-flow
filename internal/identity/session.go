package identity

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// CurrentSession describes the session behind an authenticated request.
type CurrentSession struct {
	UserID    UserID
	ExpiresAt time.Time
}

// SessionStore creates, finds, and ends sessions by the hash of their token.
type SessionStore interface {
	// PromoteLoginAttempt atomically consumes a live attempt and creates a session from it. It
	// reports false when the attempt is gone or expired.
	PromoteLoginAttempt(ctx context.Context, attempt, session TokenHash, now, expiresAt time.Time) (bool, error)
	// FindActiveSession returns ErrNotFound when no unexpired session has this hash.
	FindActiveSession(ctx context.Context, hash TokenHash, now time.Time) (CurrentSession, error)
	// DeleteActiveSession reports whether an unexpired session with this hash was ended.
	DeleteActiveSession(ctx context.Context, hash TokenHash, now time.Time) (bool, error)
}

// Authenticate returns the session of a bearer token. It returns ErrUnauthenticated when the token
// is malformed, unknown, ended, or expired.
func (s *Service) Authenticate(ctx context.Context, rawToken string) (CurrentSession, error) {
	token, err := ParseToken(rawToken)
	if err != nil {
		return CurrentSession{}, ErrUnauthenticated
	}
	session, err := s.Sessions.FindActiveSession(ctx, token.Hash(), s.Clock.Now())
	if errors.Is(err, ErrNotFound) {
		return CurrentSession{}, ErrUnauthenticated
	}
	if err != nil {
		return CurrentSession{}, fmt.Errorf("find session: %w", err)
	}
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

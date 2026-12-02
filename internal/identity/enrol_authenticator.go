package identity

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/totp"
)

const recentSecondFactor = 15 * time.Minute

// AuthenticatorEnrolments keeps an authenticator secret until the User proves it.
type AuthenticatorEnrolments interface {
	// StagePendingSecret keeps sealed as the User's pending secret and returns the User's email.
	StagePendingSecret(ctx context.Context, user UserID, sealed []byte) (Email, error)
	// PendingSecret returns ErrNotFound when the User has no pending secret.
	PendingSecret(ctx context.Context, user UserID) ([]byte, error)
	// ConfirmPendingSecret makes the pending secret the User's second factor with step as the last
	// accepted one, and reports false when no pending secret remains.
	ConfirmPendingSecret(ctx context.Context, user UserID, step int64) (bool, error)
}

// HasRecentSecondFactor reports whether session's second factor was completed within the last 15
// minutes.
func (s *Service) HasRecentSecondFactor(session CurrentSession) bool {
	return s.Clock.Now().Sub(session.SecondFactorAt) <= recentSecondFactor
}

// StartAuthenticatorEnrolment stages a new authenticator secret for the User of session and returns
// the otpauth URI that enrols it. It returns ErrRecentSecondFactorRequired unless the session's
// second factor is recent.
func (s *Service) StartAuthenticatorEnrolment(ctx context.Context, session CurrentSession) (string, error) {
	if !s.HasRecentSecondFactor(session) {
		return "", ErrRecentSecondFactorRequired
	}
	secret := make([]byte, secondFactorSecretBytes)
	if _, err := io.ReadFull(s.Randomness, secret); err != nil {
		return "", fmt.Errorf("generate authenticator secret: %w", err)
	}
	sealed, err := s.Sealer.Seal(secret, []byte(session.UserID))
	if err != nil {
		return "", fmt.Errorf("seal authenticator secret: %w", err)
	}
	email, err := s.Enrolments.StagePendingSecret(ctx, session.UserID, sealed)
	if err != nil {
		return "", fmt.Errorf("stage authenticator secret: %w", err)
	}
	return totp.ProvisioningURI(authenticatorIssuer, string(email), secret), nil
}

// ConfirmAuthenticatorEnrolment makes the staged authenticator the User's second factor once it
// shows a valid code. It returns ErrRecentSecondFactorRequired, ErrNoPendingAuthenticator, or
// ErrInvalidSecondFactorCode.
func (s *Service) ConfirmAuthenticatorEnrolment(ctx context.Context, session CurrentSession, code string) error {
	if !s.HasRecentSecondFactor(session) {
		return ErrRecentSecondFactorRequired
	}
	sealed, err := s.Enrolments.PendingSecret(ctx, session.UserID)
	if err != nil {
		return fmt.Errorf("read pending authenticator: %w", err)
	}
	secret, err := s.Secrets.Open(sealed, []byte(session.UserID))
	if err != nil {
		return fmt.Errorf("open pending authenticator: %w", err)
	}
	step, matched := totp.Match(secret, code, s.Clock.Now(), 0)
	if !matched {
		return ErrInvalidSecondFactorCode
	}
	confirmed, err := s.Enrolments.ConfirmPendingSecret(ctx, session.UserID, step)
	if err != nil {
		return fmt.Errorf("confirm authenticator: %w", err)
	}
	if !confirmed {
		return ErrNoPendingAuthenticator
	}
	return nil
}

package identity

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	recoveryLifetime = 30 * time.Minute
	maxRecoveryTries = 5
	recoveryLinkPath = "/password-recovery/"
)

// RecoveryMessage is the email that delivers a password recovery link.
type RecoveryMessage struct {
	To       Email
	Link     string
	ValidFor time.Duration
}

// PasswordChangedMessage tells a User their password changed and every session ended.
type PasswordChangedMessage struct {
	To Email
}

// RecoveryMailer emails recovery links and password change notices.
type RecoveryMailer interface {
	SendRecoveryLink(ctx context.Context, message RecoveryMessage) error
	SendPasswordChanged(ctx context.Context, message PasswordChangedMessage) error
	SendHoldNotice(ctx context.Context, message HoldNoticeMessage) error
	SendPlatformInvitation(ctx context.Context, message PlatformInvitationMessage) error
	SendSecondFactorAlert(ctx context.Context, message SecondFactorAlertMessage) error
}

// RecoveryStore keeps password recoveries by the hash of their token.
type RecoveryStore interface {
	CreateRecovery(ctx context.Context, hash TokenHash, user UserID, expiresAt time.Time) error
	// FindRecovery returns ErrNotFound unless the recovery is unused, unexpired at now, and has tries left.
	FindRecovery(ctx context.Context, hash TokenHash, now time.Time, maxTries int) (Recovery, error)
	// FailRecovery counts one refused completion.
	FailRecovery(ctx context.Context, hash TokenHash) error
	// CompletePasswordRecovery atomically consumes the recovery, stores the password and step, and ends
	// every session and login attempt of the User. It reports false when the recovery was already used
	// or the step was already accepted.
	CompletePasswordRecovery(ctx context.Context, change NewPassword) (bool, error)
}

// RequestRecovery emails a single-use recovery link valid for 30 minutes to a User who can log in.
// Unknown emails and Dormant Users get the same result and no email. Every request counts toward the
// limits per email and per client, which return *ratelimit.TooManyError alike for every email.
func (s *Service) RequestRecovery(ctx context.Context, rawEmail string) error {
	subjects := recoverySubjects(ctx, rawEmail)
	if err := s.checkAll(ctx, subjects); err != nil {
		return err
	}
	if err := s.recordAll(ctx, subjects); err != nil {
		return err
	}
	email, err := ParseEmail(rawEmail)
	if err != nil {
		return nil
	}
	now := s.Clock.Now()
	credentials, err := s.Credentials.FindCredentials(ctx, email, now)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find credentials: %w", err)
	}
	token, err := GenerateToken(s.Randomness)
	if err != nil {
		return err
	}
	if err := s.Recoveries.CreateRecovery(ctx, token.Hash(), credentials.UserID, now.Add(recoveryLifetime)); err != nil {
		return fmt.Errorf("create recovery: %w", err)
	}
	message := RecoveryMessage{To: credentials.Email, Link: s.BaseURL + recoveryLinkPath + string(token), ValidFor: recoveryLifetime}
	if err := s.RecoveryMail.SendRecoveryLink(ctx, message); err != nil {
		return fmt.Errorf("send recovery link: %w", err)
	}
	return nil
}

// ViewRecovery tells whether a recovery link still works, consuming nothing, and which second factor
// completing it needs. It returns ErrRecoveryUnavailable when the link is unknown, used, or expired.
func (s *Service) ViewRecovery(ctx context.Context, rawToken string) (Recovery, SecondFactor, error) {
	_, recovery, err := s.findRecovery(ctx, rawToken)
	if err != nil {
		return Recovery{}, "", err
	}
	return recovery, secondFactorOf(recovery.SealedSecret), nil
}

func secondFactorOf(sealed []byte) SecondFactor {
	if sealed == nil {
		return SecondFactorEmailCode
	}
	return SecondFactorAuthenticatorApp
}

func (s *Service) findRecovery(ctx context.Context, rawToken string) (Token, Recovery, error) {
	token, err := ParseToken(rawToken)
	if err != nil {
		return "", Recovery{}, ErrRecoveryUnavailable
	}
	recovery, err := s.Recoveries.FindRecovery(ctx, token.Hash(), s.Clock.Now(), maxRecoveryTries)
	if errors.Is(err, ErrNotFound) {
		return "", Recovery{}, ErrRecoveryUnavailable
	}
	if err != nil {
		return "", Recovery{}, fmt.Errorf("find recovery: %w", err)
	}
	return token, recovery, nil
}

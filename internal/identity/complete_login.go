package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
	"github.com/RenatoValentim/meet-flow/internal/totp"
)

// NewLoginAttempt is a login attempt waiting for its second factor. EmailCodeHash is set only for a
// User who logs in with email codes.
type NewLoginAttempt struct {
	Hash          TokenHash
	User          UserID
	ExpiresAt     time.Time
	EmailCodeHash []byte
}

// ClaimedTry is a login attempt with one second-factor try reserved for the caller.
type ClaimedTry struct {
	UserID           UserID
	Email            Email
	EmailCodeHash    []byte
	SealedSecret     []byte
	LastAcceptedStep int64
	TriesUsed        int
}

// LoginAttemptStore keeps login attempts between the password and second-factor steps.
type LoginAttemptStore interface {
	CreateLoginAttempt(ctx context.Context, attempt NewLoginAttempt) error
	// ClaimSecondFactorTry atomically reserves one try. It returns ErrNotFound when the attempt is
	// unknown, expired, or has already used maxTries.
	ClaimSecondFactorTry(ctx context.Context, hash TokenHash, now time.Time, maxTries int) (ClaimedTry, error)
	// AcceptSecondFactorStep atomically records step and reports false unless it is newer than the
	// last accepted step.
	AcceptSecondFactorStep(ctx context.Context, user UserID, step int64) (bool, error)
	DeleteLoginAttempt(ctx context.Context, hash TokenHash) error
}

// CompleteLogin checks a second-factor code for a login attempt and, on success, consumes the
// attempt and returns a new session token. It returns ErrInvalidSecondFactorCode when the code is
// refused and tries remain, and ErrLoginAttemptEnded when the login must restart.
func (s *Service) CompleteLogin(ctx context.Context, rawAttempt, code string) (IssuedToken, error) {
	attempt, err := ParseToken(rawAttempt)
	if err != nil {
		return IssuedToken{}, ErrLoginAttemptEnded
	}
	now := s.Clock.Now()
	claim, err := s.Attempts.ClaimSecondFactorTry(ctx, attempt.Hash(), now, maxSecondFactorTries)
	if errors.Is(err, ErrNotFound) {
		return IssuedToken{}, ErrLoginAttemptEnded
	}
	if err != nil {
		return IssuedToken{}, fmt.Errorf("claim second factor try: %w", err)
	}
	failures := []limitedSubject{{secondFactorUserRule(), string(claim.UserID)}}
	if err := s.checkAll(ctx, failures); err != nil {
		return IssuedToken{}, err
	}

	accepted, err := s.acceptCode(ctx, claim, code, now)
	if err != nil {
		return IssuedToken{}, err
	}
	if !accepted {
		if err := s.countSecondFactorFailure(ctx, claim); err != nil {
			return IssuedToken{}, err
		}
		return IssuedToken{}, s.refuseCode(ctx, attempt, claim)
	}
	return s.promote(ctx, attempt, claim.UserID, now)
}

func (s *Service) acceptCode(ctx context.Context, claim ClaimedTry, code string, now time.Time) (bool, error) {
	if claim.EmailCodeHash != nil {
		return emailCodeMatches(claim.EmailCodeHash, code), nil
	}
	secret, err := s.Secrets.Open(claim.SealedSecret, []byte(claim.UserID))
	if err != nil {
		return false, fmt.Errorf("open second factor secret: %w", err)
	}
	step, matched := totp.Match(secret, code, now, claim.LastAcceptedStep)
	if !matched {
		return false, nil
	}
	accepted, err := s.Attempts.AcceptSecondFactorStep(ctx, claim.UserID, step)
	if err != nil {
		return false, fmt.Errorf("accept second factor step: %w", err)
	}
	return accepted, nil
}

func (s *Service) countSecondFactorFailure(ctx context.Context, claim ClaimedTry) error {
	rule := secondFactorUserRule()
	if err := s.recordAll(ctx, []limitedSubject{{rule, string(claim.UserID)}}); err != nil {
		return err
	}
	if err := ratelimit.Check(ctx, s.Limits, rule, string(claim.UserID), s.Clock.Now()); err == nil {
		return nil
	}
	if err := s.RecoveryMail.SendSecondFactorAlert(ctx, SecondFactorAlertMessage{To: claim.Email}); err != nil {
		return fmt.Errorf("send second factor alert: %w", err)
	}
	return nil
}

func (s *Service) refuseCode(ctx context.Context, attempt Token, claim ClaimedTry) error {
	if claim.TriesUsed < maxSecondFactorTries {
		return ErrInvalidSecondFactorCode
	}
	if err := s.Attempts.DeleteLoginAttempt(ctx, attempt.Hash()); err != nil {
		return fmt.Errorf("delete login attempt: %w", err)
	}
	return ErrLoginAttemptEnded
}

func (s *Service) promote(ctx context.Context, attempt Token, user UserID, now time.Time) (IssuedToken, error) {
	organization, admin, err := s.startingOrganization(ctx, user)
	if err != nil {
		return IssuedToken{}, err
	}
	session, err := GenerateToken(s.Randomness)
	if err != nil {
		return IssuedToken{}, err
	}
	started := StartedSession{ExpiresAt: now.Add(userSessionLifetime), ActiveOrganization: organization}
	if admin {
		started.ExpiresAt = now.Add(platformAdminSessionLifetime)
	}
	promoted, err := s.Sessions.PromoteLoginAttempt(ctx, attempt.Hash(), session.Hash(), now, started)
	if err != nil {
		return IssuedToken{}, fmt.Errorf("promote login attempt: %w", err)
	}
	if !promoted {
		return IssuedToken{}, ErrLoginAttemptEnded
	}
	return IssuedToken{Token: session, ExpiresAt: started.ExpiresAt, ActiveOrganization: organization}, nil
}

// StartSession starts a session for user, who has just proven every factor of their login, such as when
// accepting the invitation that created it. The session has a new token, as after a login. It returns
// ErrLoginAttemptEnded when the user can no longer log in.
func (s *Service) StartSession(ctx context.Context, user UserID) (IssuedToken, error) {
	now := s.Clock.Now()
	attempt, err := GenerateToken(s.Randomness)
	if err != nil {
		return IssuedToken{}, err
	}
	err = s.Attempts.CreateLoginAttempt(ctx, NewLoginAttempt{Hash: attempt.Hash(), User: user, ExpiresAt: now.Add(loginAttemptLifetime)})
	if err != nil {
		return IssuedToken{}, fmt.Errorf("create login attempt: %w", err)
	}
	return s.promote(ctx, attempt, user, now)
}

package identity

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Credentials are what login needs to check a User's password.
type Credentials struct {
	UserID       UserID
	Email        Email
	PasswordHash string
	SecondFactor SecondFactor
}

// CredentialStore finds the credentials of Users who may log in.
type CredentialStore interface {
	// FindCredentials first ends the User's Memberships whose end date is due at now. It returns
	// ErrNotFound when no such User may log in.
	FindCredentials(ctx context.Context, email Email, now time.Time) (Credentials, error)
}

// BeginLogin checks an email and password and returns a short-lived login attempt token that can
// only submit a second factor. It returns ErrInvalidCredentials for any wrong or unknown pair, and
// *ratelimit.TooManyError once failures for the email, the client, or both reach their limits,
// before any password is hashed.
func (s *Service) BeginLogin(ctx context.Context, rawEmail, password string) (IssuedToken, error) {
	subjects := loginSubjects(ctx, rawEmail)
	if err := s.checkAll(ctx, subjects); err != nil {
		return IssuedToken{}, err
	}
	issued, err := s.beginLogin(ctx, rawEmail, password)
	if errors.Is(err, ErrInvalidCredentials) {
		if recordErr := s.recordAll(ctx, subjects); recordErr != nil {
			return IssuedToken{}, recordErr
		}
	}
	return issued, err
}

func (s *Service) beginLogin(ctx context.Context, rawEmail, password string) (IssuedToken, error) {
	if ValidatePassword(password) != nil {
		return IssuedToken{}, ErrInvalidCredentials
	}
	credentials, known, err := s.lookUpCredentials(ctx, rawEmail)
	if err != nil {
		return IssuedToken{}, err
	}
	matches, err := s.Hasher.Verify(ctx, credentials.PasswordHash, password)
	if err != nil {
		return IssuedToken{}, fmt.Errorf("verify password: %w", err)
	}
	if !matches || !known {
		return IssuedToken{}, ErrInvalidCredentials
	}
	return s.issueLoginAttempt(ctx, credentials, s.Clock.Now())
}

func (s *Service) lookUpCredentials(ctx context.Context, rawEmail string) (Credentials, bool, error) {
	decoy := Credentials{PasswordHash: s.decoyHash}
	email, err := ParseEmail(rawEmail)
	if err != nil {
		return decoy, false, nil
	}
	credentials, err := s.Credentials.FindCredentials(ctx, email, s.Clock.Now())
	if errors.Is(err, ErrNotFound) {
		return decoy, false, nil
	}
	if err != nil {
		return Credentials{}, false, fmt.Errorf("find credentials: %w", err)
	}
	return credentials, true, nil
}

func (s *Service) issueLoginAttempt(ctx context.Context, credentials Credentials, now time.Time) (IssuedToken, error) {
	token, err := GenerateToken(s.Randomness)
	if err != nil {
		return IssuedToken{}, err
	}
	var codeHash []byte
	if credentials.SecondFactor == SecondFactorEmailCode {
		if codeHash, err = s.emailLoginCode(ctx, credentials.UserID, credentials.Email); err != nil {
			return IssuedToken{}, err
		}
	}
	expiresAt := now.Add(loginAttemptLifetime)
	attempt := NewLoginAttempt{Hash: token.Hash(), User: credentials.UserID, ExpiresAt: expiresAt, EmailCodeHash: codeHash}
	if err := s.Attempts.CreateLoginAttempt(ctx, attempt); err != nil {
		return IssuedToken{}, fmt.Errorf("create login attempt: %w", err)
	}
	return IssuedToken{Token: token, ExpiresAt: expiresAt, SecondFactor: credentials.SecondFactor}, nil
}

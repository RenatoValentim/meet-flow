package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"math/big"
	"time"
)

const (
	emailCodeSpace    int64 = 1_000_000
	emailCodeTemplate       = "%06d"
)

// SecondFactor is how a User proves a login after the password.
type SecondFactor string

// SecondFactorAuthenticatorApp is a code from an authenticator app.
const SecondFactorAuthenticatorApp SecondFactor = "authenticator_app"

// SecondFactorEmailCode is a single-use code emailed for each login.
const SecondFactorEmailCode SecondFactor = "email_code"

// ParseSecondFactor returns raw as a SecondFactor, taking an empty value as the authenticator app.
// It returns ErrInvalidSecondFactor for any other value.
func ParseSecondFactor(raw string) (SecondFactor, error) {
	switch SecondFactor(raw) {
	case "", SecondFactorAuthenticatorApp:
		return SecondFactorAuthenticatorApp, nil
	case SecondFactorEmailCode:
		return SecondFactorEmailCode, nil
	default:
		return "", ErrInvalidSecondFactor
	}
}

// LoginCodeMessage is the email that delivers a login code.
type LoginCodeMessage struct {
	To       Email
	Code     string
	ValidFor time.Duration
}

// LoginCodeSender emails login codes.
type LoginCodeSender interface {
	SendLoginCode(ctx context.Context, message LoginCodeMessage) error
}

func (s *Service) emailLoginCode(ctx context.Context, user UserID, to Email) ([]byte, error) {
	sends := []limitedSubject{{loginCodeSendRule(), string(user)}}
	if err := s.checkAll(ctx, sends); err != nil {
		return nil, err
	}
	if err := s.recordAll(ctx, sends); err != nil {
		return nil, err
	}
	number, err := rand.Int(s.Randomness, big.NewInt(emailCodeSpace))
	if err != nil {
		return nil, fmt.Errorf("generate login code: %w", err)
	}
	code := fmt.Sprintf(emailCodeTemplate, number.Int64())
	message := LoginCodeMessage{To: to, Code: code, ValidFor: loginAttemptLifetime}
	if err := s.Mailer.SendLoginCode(ctx, message); err != nil {
		return nil, fmt.Errorf("send login code: %w", err)
	}
	hash := sha256.Sum256([]byte(code))
	return hash[:], nil
}

func emailCodeMatches(stored []byte, code string) bool {
	hash := sha256.Sum256([]byte(code))
	return subtle.ConstantTimeCompare(stored, hash[:]) == 1
}

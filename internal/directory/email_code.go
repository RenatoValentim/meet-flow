package directory

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	emailCodeLifetime         = 10 * time.Minute
	emailCodeMaxTries         = 5
	emailCodeSendLimit        = 3
	emailCodeSendWindow       = 15 * time.Minute
	emailCodeSpace      int64 = 1_000_000
)

// CodeHash is the only form of an email code that is stored.
type CodeHash [sha256.Size]byte

// EmailCodeMessage is the email that delivers a code.
type EmailCodeMessage struct {
	To       identity.Email
	Code     string
	ValidFor time.Duration
}

// EmailCodeStore keeps the email code of each Invitation.
type EmailCodeStore interface {
	// StoreEmailCode replaces the code of the Invitation and restores its tries.
	StoreEmailCode(ctx context.Context, id InvitationID, hash CodeHash, expiresAt time.Time) error
	// ClaimEmailCodeTry atomically reserves one try and returns the stored hash. It returns
	// identity.ErrNotFound when there is no code, it expired, or maxTries were used.
	ClaimEmailCodeTry(ctx context.Context, id InvitationID, now time.Time, maxTries int) (CodeHash, error)
	// ConfirmEmailCode atomically consumes the code if it still has this hash and stores the proof
	// hash. It reports whether it did.
	ConfirmEmailCode(ctx context.Context, id InvitationID, hash CodeHash, proof identity.TokenHash) (bool, error)
}

// SendEmailCode emails a new 6-digit code to the invited email, replacing any earlier code. It
// returns ErrInvitationUnavailable, ErrInvitationExpired, or *TooManyAttemptsError.
func (s *Service) SendEmailCode(ctx context.Context, client, rawToken string) error {
	invitation, err := s.lookup(ctx, client, rawToken)
	if err != nil {
		return err
	}
	subject := string(invitation.ID)
	if err := s.checkLimit(ctx, ScopeEmailCodeSend, subject, emailCodeSendLimit, emailCodeSendWindow); err != nil {
		return err
	}
	code, err := s.newCode()
	if err != nil {
		return err
	}
	now := s.Clock.Now()
	if err := s.Codes.StoreEmailCode(ctx, invitation.ID, hashCode(invitation.ID, code), now.Add(emailCodeLifetime)); err != nil {
		return fmt.Errorf("store email code: %w", err)
	}
	if err := s.Limiter.Record(ctx, ScopeEmailCodeSend, subject, now); err != nil {
		return fmt.Errorf("record code send: %w", err)
	}
	message := EmailCodeMessage{To: invitation.Email, Code: code, ValidFor: emailCodeLifetime}
	if err := s.Mailer.SendEmailCode(ctx, message); err != nil {
		return fmt.Errorf("send email code: %w", err)
	}
	return nil
}

// ConfirmEmailCode checks a code sent to the invited email and returns the proof token that the
// following steps require. It returns ErrInvitationUnavailable, ErrInvitationExpired,
// ErrEmailCodeInvalid, ErrEmailCodeNotActive, or *TooManyAttemptsError.
func (s *Service) ConfirmEmailCode(ctx context.Context, client, rawToken, code string) (identity.Token, error) {
	invitation, err := s.lookup(ctx, client, rawToken)
	if err != nil {
		return "", err
	}
	stored, err := s.Codes.ClaimEmailCodeTry(ctx, invitation.ID, s.Clock.Now(), emailCodeMaxTries)
	if errors.Is(err, identity.ErrNotFound) {
		return "", ErrEmailCodeNotActive
	}
	if err != nil {
		return "", fmt.Errorf("claim email code try: %w", err)
	}
	given := hashCode(invitation.ID, strings.TrimSpace(code))
	if subtle.ConstantTimeCompare(stored[:], given[:]) != 1 {
		return "", s.countFailure(ctx, client, ErrEmailCodeInvalid)
	}
	return s.issueProof(ctx, invitation.ID, stored)
}

func (s *Service) issueProof(ctx context.Context, id InvitationID, hash CodeHash) (identity.Token, error) {
	proof, err := identity.GenerateToken(s.Randomness)
	if err != nil {
		return "", err
	}
	confirmed, err := s.Codes.ConfirmEmailCode(ctx, id, hash, proof.Hash())
	if err != nil {
		return "", fmt.Errorf("confirm email code: %w", err)
	}
	if !confirmed {
		return "", ErrEmailCodeNotActive
	}
	return proof, nil
}

func (s *Service) newCode() (string, error) {
	number, err := rand.Int(s.Randomness, big.NewInt(emailCodeSpace))
	if err != nil {
		return "", fmt.Errorf("generate email code: %w", err)
	}
	return fmt.Sprintf("%06d", number.Int64()), nil
}

func hashCode(id InvitationID, code string) CodeHash {
	return sha256.Sum256([]byte(string(id) + ":" + code))
}

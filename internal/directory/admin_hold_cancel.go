package directory

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

// HoldCancellations cancel Admin Recovery Holds through their single-use link.
type HoldCancellations interface {
	// HoldUntil returns when the running, uncancelled hold with hash ends at now, or
	// identity.ErrNotFound.
	HoldUntil(ctx context.Context, hash identity.TokenHash, now time.Time) (time.Time, error)
	// CancelHold cancels the running hold with hash, suspends its Membership, and stores an Audit
	// Record with recordID, in one transaction. It returns identity.ErrNotFound when no running hold
	// has that hash.
	CancelHold(ctx context.Context, hash identity.TokenHash, now time.Time, recordID string) error
}

// ViewHold tells until when an Admin Recovery Hold runs, consuming nothing. It returns
// ErrHoldUnavailable when the link is unknown, used, or the hold already ended.
func (s *Service) ViewHold(ctx context.Context, rawToken string) (time.Time, error) {
	token, err := identity.ParseToken(rawToken)
	if err != nil {
		return time.Time{}, ErrHoldUnavailable
	}
	until, err := s.Holds.HoldUntil(ctx, token.Hash(), s.Clock.Now())
	if err != nil {
		return time.Time{}, holdFailure(err)
	}
	return until, nil
}

// CancelHold cancels an Admin Recovery Hold through its link, which suspends the held Membership so
// an unrecognized recovery cannot reach the Organization. It returns ErrHoldUnavailable.
func (s *Service) CancelHold(ctx context.Context, rawToken string) error {
	token, err := identity.ParseToken(rawToken)
	if err != nil {
		return ErrHoldUnavailable
	}
	recordID, err := uuid.NewRandomFromReader(s.Randomness)
	if err != nil {
		return fmt.Errorf("generate audit record id: %w", err)
	}
	if err := s.Holds.CancelHold(ctx, token.Hash(), s.Clock.Now(), recordID.String()); err != nil {
		return holdFailure(err)
	}
	return nil
}

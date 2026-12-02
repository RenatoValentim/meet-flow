package identity

import (
	"context"
	"fmt"
	"time"
)

// UserBlock blocks or unblocks a User across the platform.
type UserBlock struct {
	Email    Email
	By       UserID
	Blocked  bool
	At       time.Time
	RecordID string
}

// UserBlocks keeps which Users are blocked.
type UserBlocks interface {
	// SetUserBlock blocks or unblocks the User with the email, ending every session and login attempt
	// when blocking, with a platform Audit Record. It returns ErrUserNotFound, or ErrSelfBlock without
	// changing anything when the User is the one blocking.
	SetUserBlock(ctx context.Context, block UserBlock) error
}

// SetBlock blocks a User across the platform during a security incident, which ends all their
// sessions and refuses their logins, or lifts the block, on behalf of a Platform Admin with a recent
// second factor. No Organization is told. It returns ErrPlatformAdminRequired,
// ErrRecentSecondFactorRequired, ErrInvalidEmail, ErrUserNotFound, or ErrSelfBlock.
func (s *Service) SetBlock(ctx context.Context, session CurrentSession, rawEmail string, blocked bool) error {
	if err := s.requirePlatformAdmin(ctx, session); err != nil {
		return err
	}
	email, err := ParseEmail(rawEmail)
	if err != nil {
		return err
	}
	ids, err := newUUIDs(s.Randomness, 1)
	if err != nil {
		return err
	}
	block := UserBlock{Email: email, By: session.UserID, Blocked: blocked, At: s.Clock.Now(), RecordID: ids[0]}
	if err := s.Blocks.SetUserBlock(ctx, block); err != nil {
		return fmt.Errorf("set user block: %w", err)
	}
	return nil
}

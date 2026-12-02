package identity

import (
	"context"
	"errors"
	"fmt"
)

// PlatformAdmins lists the Platform Admins to a Platform Admin. It returns ErrPlatformAdminRequired or
// ErrRecentSecondFactorRequired.
func (s *Service) PlatformAdmins(ctx context.Context, session CurrentSession) ([]PlatformAdminSummary, error) {
	if err := s.requirePlatformAdmin(ctx, session); err != nil {
		return nil, err
	}
	admins, err := s.Platform.PlatformAdmins(ctx)
	if err != nil {
		return nil, fmt.Errorf("list platform admins: %w", err)
	}
	return admins, nil
}

// AuthorizePlatformRecovery lets another Platform Admin replace a lost second factor within the next
// hour. Nobody authorizes their own recovery, so a sole Platform Admin is recovered only outside the
// application. It returns ErrPlatformAdminRequired, ErrRecentSecondFactorRequired,
// ErrSelfAuthorization, or ErrPlatformAdminNotFound.
func (s *Service) AuthorizePlatformRecovery(ctx context.Context, session CurrentSession, rawTarget string) error {
	if err := s.requirePlatformAdmin(ctx, session); err != nil {
		return err
	}
	target, err := ParseOrganizationID(rawTarget)
	if err != nil {
		return ErrPlatformAdminNotFound
	}
	if UserID(target) == session.UserID {
		return ErrSelfAuthorization
	}
	ids, err := newUUIDs(s.Randomness, 1)
	if err != nil {
		return err
	}
	now := s.Clock.Now()
	authorized, err := s.PlatformRecovery.AuthorizePlatformRecovery(ctx, UserID(target), session.UserID, now.Add(platformRecoveryWindow), ids[0], now)
	if err != nil {
		return fmt.Errorf("authorize platform recovery: %w", err)
	}
	if !authorized {
		return ErrPlatformAdminNotFound
	}
	return nil
}

func (s *Service) checkPlatformRecovery(ctx context.Context, user UserID, factor SecondFactor) error {
	platform, authorized, err := s.PlatformRecovery.PlatformRecoveryStanding(ctx, user, s.Clock.Now())
	if err != nil {
		return fmt.Errorf("check platform recovery: %w", err)
	}
	if !platform {
		return nil
	}
	if !authorized {
		return ErrRecoveryAuthorizationRequired
	}
	if factor == SecondFactorEmailCode {
		return ErrAdminNeedsAuthenticator
	}
	return nil
}

func notFoundAs(err, replacement error) error {
	if errors.Is(err, ErrNotFound) {
		return replacement
	}
	return err
}

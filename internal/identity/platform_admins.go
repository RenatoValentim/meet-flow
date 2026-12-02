package identity

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/totp"
)

const (
	platformInvitationLifetime = 7 * 24 * time.Hour
	platformRecoveryWindow     = time.Hour
	platformInvitationPath     = "/platform-admin-invitations/"
)

func (s *Service) requirePlatformAdmin(ctx context.Context, session CurrentSession) error {
	admin, err := s.Access.IsPlatformAdmin(ctx, session.UserID)
	if err != nil {
		return fmt.Errorf("check platform admin: %w", err)
	}
	if !admin {
		return ErrPlatformAdminRequired
	}
	if !s.HasRecentSecondFactor(session) {
		return ErrRecentSecondFactorRequired
	}
	return nil
}

// InvitePlatformAdmin emails a person a link to become a Platform Admin, on behalf of a Platform
// Admin whose second factor is recent. It returns ErrPlatformAdminRequired,
// ErrRecentSecondFactorRequired, ErrInvalidEmail, or ErrEmailInUse.
func (s *Service) InvitePlatformAdmin(ctx context.Context, session CurrentSession, rawEmail string) error {
	if err := s.requirePlatformAdmin(ctx, session); err != nil {
		return err
	}
	email, err := ParseEmail(rawEmail)
	if err != nil {
		return err
	}
	token, err := GenerateToken(s.Randomness)
	if err != nil {
		return err
	}
	ids, err := newUUIDs(s.Randomness, 2)
	if err != nil {
		return err
	}
	now := s.Clock.Now()
	invitation := PlatformAdminInvitation{Token: token.Hash(), Email: email, UserID: UserID(ids[0]), InvitedBy: session.UserID,
		ExpiresAt: now.Add(platformInvitationLifetime), RecordID: ids[1], At: now}
	if err := s.Platform.CreatePlatformAdminInvitation(ctx, invitation); err != nil {
		return fmt.Errorf("create platform admin invitation: %w", err)
	}
	message := PlatformInvitationMessage{To: email, Link: s.BaseURL + platformInvitationPath + string(token), ExpiresAt: invitation.ExpiresAt}
	if err := s.RecoveryMail.SendPlatformInvitation(ctx, message); err != nil {
		return fmt.Errorf("send platform admin invitation: %w", err)
	}
	return nil
}

func newUUIDs(randomness io.Reader, count int) ([]string, error) {
	ids := make([]string, count)
	for i := range ids {
		id, err := uuid.NewRandomFromReader(randomness)
		if err != nil {
			return nil, fmt.Errorf("generate identifier: %w", err)
		}
		ids[i] = id.String()
	}
	return ids, nil
}

func (s *Service) findPlatformInvitation(ctx context.Context, rawToken string) (Token, PendingPlatformAdmin, error) {
	token, err := ParseToken(rawToken)
	if err != nil {
		return "", PendingPlatformAdmin{}, ErrInvitationUnavailable
	}
	pending, err := s.Platform.FindPlatformAdminInvitation(ctx, token.Hash(), s.Clock.Now())
	if err != nil {
		return "", PendingPlatformAdmin{}, notFoundAs(err, ErrInvitationUnavailable)
	}
	return token, pending, nil
}

// SetUpPlatformAdmin stages the password and a new authenticator of an invited Platform Admin and
// returns the otpauth URI to confirm. Platform Admins always use an authenticator app. It returns
// ErrInvitationUnavailable or the errors of ValidateNewPassword.
func (s *Service) SetUpPlatformAdmin(ctx context.Context, rawToken, password string) (string, error) {
	token, pending, err := s.findPlatformInvitation(ctx, rawToken)
	if err != nil {
		return "", err
	}
	if err := ValidateNewPassword(password); err != nil {
		return "", err
	}
	hash, err := s.Hasher.Hash(ctx, password)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	secret := make([]byte, secondFactorSecretBytes)
	if _, err := io.ReadFull(s.Randomness, secret); err != nil {
		return "", fmt.Errorf("generate authenticator secret: %w", err)
	}
	sealed, err := s.Sealer.Seal(secret, []byte(pending.UserID))
	if err != nil {
		return "", fmt.Errorf("seal authenticator secret: %w", err)
	}
	if err := s.Platform.StagePlatformAdmin(ctx, token.Hash(), hash, sealed); err != nil {
		return "", fmt.Errorf("stage platform admin: %w", err)
	}
	return totp.ProvisioningURI(authenticatorIssuer, string(pending.Email), secret), nil
}

// AcceptPlatformAdmin makes the invited person a Platform Admin once their staged authenticator
// shows a valid code. It returns ErrInvitationUnavailable, ErrNoPendingAuthenticator, or
// ErrInvalidSecondFactorCode.
func (s *Service) AcceptPlatformAdmin(ctx context.Context, rawToken, code string) error {
	token, pending, err := s.findPlatformInvitation(ctx, rawToken)
	if err != nil {
		return err
	}
	if pending.StagedSecret == nil {
		return ErrNoPendingAuthenticator
	}
	secret, err := s.Secrets.Open(pending.StagedSecret, []byte(pending.UserID))
	if err != nil {
		return fmt.Errorf("open staged authenticator: %w", err)
	}
	step, matched := totp.Match(secret, code, s.Clock.Now(), 0)
	if !matched {
		return ErrInvalidSecondFactorCode
	}
	ids, err := newUUIDs(s.Randomness, 1)
	if err != nil {
		return err
	}
	accepted, err := s.Platform.AcceptPlatformAdmin(ctx, token.Hash(), s.Clock.Now(), step, ids[0])
	if err != nil {
		return fmt.Errorf("accept platform admin: %w", err)
	}
	if !accepted {
		return ErrInvitationUnavailable
	}
	return nil
}

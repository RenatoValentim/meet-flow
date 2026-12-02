package identity

import (
	"context"
	"fmt"
	"io"

	"github.com/RenatoValentim/meet-flow/internal/totp"
)

// LostFactorStore keeps the new password and authenticator chosen through a recovery link.
type LostFactorStore interface {
	// StageRecoveryFactor keeps the hashed password and sealed secret on the live recovery.
	StageRecoveryFactor(ctx context.Context, hash TokenHash, passwordHash string, sealed []byte) error
	// IsOrganizationAdminAnywhere reports whether user holds an active Organization Admin Membership.
	IsOrganizationAdminAnywhere(ctx context.Context, user UserID) (bool, error)
}

// ReplaceLostFactor starts replacing a lost second factor through a recovery link. For an
// authenticator app it stages the new password and a new secret and returns the otpauth URI to
// confirm. For email codes, allowed only to a User who is no Organization Admin, it completes at
// once and returns an empty URI. It returns ErrRecoveryUnavailable, the errors of
// ValidateNewPassword, ErrInvalidSecondFactor, or ErrAdminNeedsAuthenticator.
func (s *Service) ReplaceLostFactor(ctx context.Context, rawToken, password, rawFactor string) (string, error) {
	token, recovery, err := s.findRecovery(ctx, rawToken)
	if err != nil {
		return "", err
	}
	if err := ValidateNewPassword(password); err != nil {
		return "", err
	}
	factor, err := ParseSecondFactor(rawFactor)
	if err != nil {
		return "", err
	}
	if err := s.checkPlatformRecovery(ctx, recovery.UserID, factor); err != nil {
		return "", err
	}
	hash, err := s.Hasher.Hash(ctx, password)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	if factor == SecondFactorEmailCode {
		return "", s.moveToEmailCodes(ctx, token, recovery, hash)
	}
	secret := make([]byte, secondFactorSecretBytes)
	if _, err := io.ReadFull(s.Randomness, secret); err != nil {
		return "", fmt.Errorf("generate authenticator secret: %w", err)
	}
	sealed, err := s.Sealer.Seal(secret, []byte(recovery.UserID))
	if err != nil {
		return "", fmt.Errorf("seal authenticator secret: %w", err)
	}
	if err := s.LostFactors.StageRecoveryFactor(ctx, token.Hash(), hash, sealed); err != nil {
		return "", fmt.Errorf("stage recovery factor: %w", err)
	}
	return totp.ProvisioningURI(authenticatorIssuer, string(recovery.Email), secret), nil
}

func (s *Service) moveToEmailCodes(ctx context.Context, token Token, recovery Recovery, passwordHash string) error {
	admin, err := s.LostFactors.IsOrganizationAdminAnywhere(ctx, recovery.UserID)
	if err != nil {
		return fmt.Errorf("check organization admin: %w", err)
	}
	if admin {
		return ErrAdminNeedsAuthenticator
	}
	change := NewPassword{Recovery: token.Hash(), User: recovery.UserID, PasswordHash: passwordHash, At: s.Clock.Now(), ReplaceSecret: true}
	return s.finishRecovery(ctx, change, recovery.Email, nil)
}

// ConfirmLostFactor finishes replacing a lost second factor once the staged authenticator shows a
// valid code. Every Organization where the User is an Organization Admin gets an Admin Recovery Hold
// of 24 hours before the new password is stored, and its other Organization Admins and Organization
// Contact are told how to cancel it. It returns ErrRecoveryUnavailable, ErrNoPendingAuthenticator, or
// ErrInvalidSecondFactorCode.
func (s *Service) ConfirmLostFactor(ctx context.Context, rawToken, code string) error {
	token, recovery, err := s.findRecovery(ctx, rawToken)
	if err != nil {
		return err
	}
	if recovery.StagedSecret == nil {
		return ErrNoPendingAuthenticator
	}
	secret, err := s.Secrets.Open(recovery.StagedSecret, []byte(recovery.UserID))
	if err != nil {
		return fmt.Errorf("open staged authenticator: %w", err)
	}
	step, matched := totp.Match(secret, code, s.Clock.Now(), 0)
	if !matched {
		if err := s.Recoveries.FailRecovery(ctx, token.Hash()); err != nil {
			return fmt.Errorf("count recovery failure: %w", err)
		}
		return ErrInvalidSecondFactorCode
	}
	notices, err := s.startAdminHolds(ctx, recovery.UserID)
	if err != nil {
		return err
	}
	change := NewPassword{Recovery: token.Hash(), User: recovery.UserID, PasswordHash: recovery.StagedPassword, Step: step,
		At: s.Clock.Now(), ReplaceSecret: true, SealedSecret: recovery.StagedSecret}
	return s.finishRecovery(ctx, change, recovery.Email, notices)
}

func (s *Service) finishRecovery(ctx context.Context, change NewPassword, email Email, notices []HoldNoticeMessage) error {
	completed, err := s.Recoveries.CompletePasswordRecovery(ctx, change)
	if err != nil {
		return fmt.Errorf("complete recovery: %w", err)
	}
	if !completed {
		return ErrRecoveryUnavailable
	}
	for _, notice := range notices {
		if err := s.RecoveryMail.SendHoldNotice(ctx, notice); err != nil {
			return fmt.Errorf("send hold notice: %w", err)
		}
	}
	if err := s.RecoveryMail.SendPasswordChanged(ctx, PasswordChangedMessage{To: email}); err != nil {
		return fmt.Errorf("send password change notice: %w", err)
	}
	return nil
}

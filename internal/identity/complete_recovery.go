package identity

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/totp"
)

// CompleteRecovery sets a new password through a recovery link once the User's current second factor
// is proven, ends every session of the User in every Organization, and emails them a notice. A User
// who logs in with email codes is proven by the link itself. It returns ErrRecoveryUnavailable, the
// errors of ValidateNewPassword, or ErrInvalidSecondFactorCode.
func (s *Service) CompleteRecovery(ctx context.Context, rawToken, password, code string) error {
	token, recovery, err := s.findRecovery(ctx, rawToken)
	if err != nil {
		return err
	}
	if err := ValidateNewPassword(password); err != nil {
		return err
	}
	step, err := s.proveCurrentFactor(ctx, token, recovery, code)
	if err != nil {
		return err
	}
	hash, err := s.Hasher.Hash(ctx, password)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	change := NewPassword{Recovery: token.Hash(), User: recovery.UserID, PasswordHash: hash, Step: step, At: s.Clock.Now()}
	completed, err := s.Recoveries.CompletePasswordRecovery(ctx, change)
	if err != nil {
		return fmt.Errorf("complete recovery: %w", err)
	}
	if !completed {
		return ErrRecoveryUnavailable
	}
	if err := s.RecoveryMail.SendPasswordChanged(ctx, PasswordChangedMessage{To: recovery.Email}); err != nil {
		return fmt.Errorf("send password change notice: %w", err)
	}
	return nil
}

func (s *Service) proveCurrentFactor(ctx context.Context, token Token, recovery Recovery, code string) (int64, error) {
	if recovery.SealedSecret == nil {
		return 0, nil
	}
	secret, err := s.Secrets.Open(recovery.SealedSecret, []byte(recovery.UserID))
	if err != nil {
		return 0, fmt.Errorf("open second factor secret: %w", err)
	}
	step, matched := totp.Match(secret, code, s.Clock.Now(), recovery.LastAcceptedStep)
	if matched {
		return step, nil
	}
	if err := s.Recoveries.FailRecovery(ctx, token.Hash()); err != nil {
		return 0, fmt.Errorf("count recovery failure: %w", err)
	}
	return 0, ErrInvalidSecondFactorCode
}

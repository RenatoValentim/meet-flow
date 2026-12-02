package identity

import (
	"context"
	"fmt"
	"io"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/totp"
)

const (
	secondFactorSecretBytes = 20
	authenticatorIssuer     = "meet-flow"
)

// NewPlatformAdmin is a Platform Admin ready to be stored.
type NewPlatformAdmin struct {
	UserID       UserID
	Email        Email
	PasswordHash string
	SealedSecret []byte
}

// PlatformAdminCreator stores the first Platform Admin.
type PlatformAdminCreator interface {
	// CreateFirstPlatformAdmin atomically stores admin. It returns ErrPlatformAdminExists when any
	// Platform Admin already exists.
	CreateFirstPlatformAdmin(ctx context.Context, admin NewPlatformAdmin) error
}

// SecretSealer encrypts a second-factor secret for its owner.
type SecretSealer interface {
	Seal(plaintext, owner []byte) ([]byte, error)
}

// FirstPlatformAdminDependencies are the collaborators of CreateFirstPlatformAdmin.
type FirstPlatformAdminDependencies struct {
	Randomness io.Reader
	Hasher     PasswordHasher
	Secrets    SecretSealer
	Admins     PlatformAdminCreator
}

// CreateFirstPlatformAdmin creates the first Platform Admin and returns the provisioning URI for
// their authenticator app, which is shown only once. It returns ErrInvalidEmail, ErrInvalidPassword,
// or ErrPlatformAdminExists.
func CreateFirstPlatformAdmin(
	ctx context.Context, deps FirstPlatformAdminDependencies, rawEmail, password string,
) (string, error) {
	email, err := ParseEmail(rawEmail)
	if err != nil {
		return "", err
	}
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	id, err := uuid.NewRandomFromReader(deps.Randomness)
	if err != nil {
		return "", fmt.Errorf("generate user id: %w", err)
	}
	secret := make([]byte, secondFactorSecretBytes)
	if _, err := io.ReadFull(deps.Randomness, secret); err != nil {
		return "", fmt.Errorf("generate second factor secret: %w", err)
	}
	admin := NewPlatformAdmin{UserID: UserID(id.String()), Email: email}
	if admin.SealedSecret, err = deps.Secrets.Seal(secret, []byte(admin.UserID)); err != nil {
		return "", fmt.Errorf("seal second factor secret: %w", err)
	}
	if admin.PasswordHash, err = deps.Hasher.Hash(ctx, password); err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	if err := deps.Admins.CreateFirstPlatformAdmin(ctx, admin); err != nil {
		return "", fmt.Errorf("store platform admin: %w", err)
	}
	return totp.ProvisioningURI(authenticatorIssuer, string(email), secret), nil
}

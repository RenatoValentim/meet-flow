package directory

import (
	"context"
	"fmt"
	"io"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/totp"
)

const (
	secondFactorSecretBytes = 20
	authenticatorIssuer     = "meet-flow"
)

// StagedCredentials are the profile, password hash, and sealed authenticator secret kept on an
// Invitation until its authenticator app is confirmed.
type StagedCredentials struct {
	Name         string
	JobTitle     string
	PasswordHash string
	SealedSecret []byte
}

// AccountLookup tells whether an email already has a login.
type AccountLookup interface {
	HasAccount(ctx context.Context, email identity.Email) (bool, error)
}

// CredentialStager keeps the credentials chosen while accepting an Invitation.
type CredentialStager interface {
	// StageCredentials replaces any credentials already staged for the Invitation.
	StageCredentials(ctx context.Context, id InvitationID, credentials StagedCredentials) error
}

// SetUpAccount validates the profile, password, and second factor of an invited person whose email
// code was confirmed and stages them. For the authenticator app it stages a new secret and returns
// the otpauth URI that enrols it; for email codes it returns an empty string. It returns
// identity.ErrInvalidSecondFactor, ErrInvitationUnavailable, ErrInvitationExpired, ErrProofInvalid,
// ErrInvalidName, ErrInvalidJobTitle, an error matching identity.ErrInvalidPassword,
// ErrPlatformAdminCannotHoldMembership, ErrAccountExists, or *TooManyAttemptsError.
func (s *Service) SetUpAccount(
	ctx context.Context, client, rawToken, rawProof string, input AccountInput,
) (string, error) {
	invitation, err := s.lookup(ctx, client, rawToken)
	if err != nil {
		return "", err
	}
	if err := s.verifyProof(ctx, client, invitation, rawProof); err != nil {
		return "", err
	}
	name, title, err := parseProfile(input)
	if err != nil {
		return "", err
	}
	method, err := identity.ParseSecondFactor(input.SecondFactor)
	if err != nil {
		return "", err
	}
	if err := s.checkNewAccount(ctx, invitation.Email); err != nil {
		return "", err
	}
	secret, credentials, err := s.stageable(ctx, invitation, name, title, input.Password)
	if err != nil {
		return "", err
	}
	if method == identity.SecondFactorEmailCode {
		credentials.SealedSecret = nil
	}
	if err := s.Stager.StageCredentials(ctx, invitation.ID, credentials); err != nil {
		return "", fmt.Errorf("stage credentials: %w", err)
	}
	if method == identity.SecondFactorEmailCode {
		return "", nil
	}
	return totp.ProvisioningURI(authenticatorIssuer, string(invitation.Email), secret), nil
}

func parseProfile(input AccountInput) (string, string, error) {
	name, err := parseName(input.Name)
	if err != nil {
		return "", "", err
	}
	title, err := parseJobTitle(input.JobTitle)
	if err != nil {
		return "", "", err
	}
	return name, title, identity.ValidateNewPassword(input.Password)
}

func (s *Service) checkNewAccount(ctx context.Context, email identity.Email) error {
	isAdmin, err := s.Admins.IsPlatformAdminEmail(ctx, email)
	if err != nil {
		return fmt.Errorf("check platform admin: %w", err)
	}
	if isAdmin {
		return ErrPlatformAdminCannotHoldMembership
	}
	exists, err := s.Accounts.HasAccount(ctx, email)
	if err != nil {
		return fmt.Errorf("check account: %w", err)
	}
	if exists {
		return ErrAccountExists
	}
	return nil
}

func (s *Service) stageable(
	ctx context.Context, invitation StoredInvitation, name, title, password string,
) ([]byte, StagedCredentials, error) {
	secret := make([]byte, secondFactorSecretBytes)
	if _, err := io.ReadFull(s.Randomness, secret); err != nil {
		return nil, StagedCredentials{}, fmt.Errorf("generate authenticator secret: %w", err)
	}
	sealed, err := s.Sealer.Seal(secret, []byte(invitation.UserID))
	if err != nil {
		return nil, StagedCredentials{}, fmt.Errorf("seal authenticator secret: %w", err)
	}
	hash, err := s.Hasher.Hash(ctx, password)
	if err != nil {
		return nil, StagedCredentials{}, fmt.Errorf("hash password: %w", err)
	}
	return secret, StagedCredentials{Name: name, JobTitle: title, PasswordHash: hash, SealedSecret: sealed}, nil
}

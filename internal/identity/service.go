package identity

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
)

const (
	platformAdminSessionLifetime = 8 * time.Hour
	userSessionLifetime          = 30 * 24 * time.Hour
	loginAttemptLifetime         = 10 * time.Minute
	maxSecondFactorTries         = 5
)

// UserID identifies a User.
type UserID string

// Clock tells the current time.
type Clock interface {
	Now() time.Time
}

// PasswordHasher hashes passwords and verifies them against stored hashes.
type PasswordHasher interface {
	Hash(ctx context.Context, password string) (string, error)
	Verify(ctx context.Context, encoded, password string) (bool, error)
}

// SecretOpener decrypts a second-factor secret sealed for its owner.
type SecretOpener interface {
	Open(sealed, owner []byte) ([]byte, error)
}

// Dependencies are the collaborators of a Service.
type Dependencies struct {
	Clock       Clock
	Randomness  io.Reader
	Hasher      PasswordHasher
	Secrets     SecretOpener
	Credentials CredentialStore
	Attempts    LoginAttemptStore
	Sessions    SessionStore
	Access      OrganizationAccess
	Mailer      LoginCodeSender
	Sealer      SecretSealer
	Enrolments  AuthenticatorEnrolments

	BaseURL      string
	Recoveries   RecoveryStore
	RecoveryMail RecoveryMailer
	Holds        AdminHolds
	LostFactors  LostFactorStore

	Platform         PlatformAdministration
	PlatformRecovery PlatformRecoveries
	Blocks           UserBlocks
	Limits           ratelimit.Store
}

// Service runs login and session operations.
type Service struct {
	Dependencies
	decoyHash string
}

// IssuedToken is a new bearer token, the instant it stops being valid, and for a session the
// Organization it starts in, if any.
type IssuedToken struct {
	Token              Token
	ExpiresAt          time.Time
	ActiveOrganization OrganizationID
	SecondFactor       SecondFactor
}

// NewService returns a Service, preparing the decoy hash that keeps login time the same for unknown
// emails. It returns an error when the decoy hash cannot be produced.
func NewService(ctx context.Context, dependencies Dependencies) (*Service, error) {
	decoyHash, err := dependencies.Hasher.Hash(ctx, rand.Text())
	if err != nil {
		return nil, fmt.Errorf("prepare decoy hash: %w", err)
	}
	return &Service{Dependencies: dependencies, decoyHash: decoyHash}, nil
}

package directory

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// StoredInvitation is an Invitation as read from storage.
type StoredInvitation struct {
	ID               InvitationID
	OrganizationID   organizations.ID
	OrganizationName string
	DepartmentID     organizations.DepartmentID
	DepartmentName   string
	Email            identity.Email
	Role             Role
	UserID           identity.UserID
	InvitedByEmail   identity.Email
	ExpiresAt        time.Time
	Usable           bool
	Appointment      bool
	HasProof         bool
	ProofHash        identity.TokenHash
	Staged           *StagedCredentials
}

// InvitationFinder finds Invitations by the hash of their token.
type InvitationFinder interface {
	// FindInvitation returns identity.ErrNotFound when no Invitation has this hash.
	FindInvitation(ctx context.Context, hash identity.TokenHash) (StoredInvitation, error)
}

func (s *Service) lookup(ctx context.Context, client, rawToken string) (StoredInvitation, error) {
	err := s.checkLimit(ctx, ScopeInvitationFailure, client, invitationFailureLimit, invitationFailureWindow)
	if err != nil {
		return StoredInvitation{}, err
	}
	invitation, err := s.find(ctx, rawToken)
	if err != nil {
		return StoredInvitation{}, s.countFailure(ctx, client, err)
	}
	if !s.Clock.Now().Before(invitation.ExpiresAt) {
		return StoredInvitation{}, ErrInvitationExpired
	}
	return invitation, nil
}

func (s *Service) find(ctx context.Context, rawToken string) (StoredInvitation, error) {
	token, err := identity.ParseToken(rawToken)
	if err != nil {
		return StoredInvitation{}, ErrInvitationUnavailable
	}
	invitation, err := s.Finder.FindInvitation(ctx, token.Hash())
	if errors.Is(err, identity.ErrNotFound) {
		return StoredInvitation{}, ErrInvitationUnavailable
	}
	if err != nil {
		return StoredInvitation{}, fmt.Errorf("find invitation: %w", err)
	}
	if !invitation.Usable {
		return StoredInvitation{}, ErrInvitationUnavailable
	}
	return invitation, nil
}

func (s *Service) countFailure(ctx context.Context, client string, cause error) error {
	if !isClientFailure(cause) {
		return cause
	}
	if err := s.Limiter.Record(ctx, ScopeInvitationFailure, client, s.Clock.Now()); err != nil {
		return fmt.Errorf("record failure: %w", err)
	}
	return cause
}

func isClientFailure(err error) bool {
	return errors.Is(err, ErrInvitationUnavailable) || errors.Is(err, ErrEmailCodeInvalid) ||
		errors.Is(err, ErrProofInvalid) || errors.Is(err, ErrAuthenticatorCodeInvalid) ||
		errors.Is(err, ErrExistingLoginRefused)
}

package directory

import (
	"context"
	"errors"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/totp"
)

// Accept finishes an Invitation once the authenticator app shows a valid code, or at once for a
// person who chose email codes, whose email the proof already confirmed: it creates the User
// and Membership, activates the Organization, and starts the User's session, as the last step of a
// login does. It returns ErrInvitationUnavailable,
// ErrInvitationExpired, ErrProofInvalid, ErrAccountNotSetUp, ErrAuthenticatorCodeInvalid,
// ErrAccountExists, ErrPlatformAdminCannotHoldMembership, ErrOrganizationNotPending, or
// *TooManyAttemptsError.
func (s *Service) Accept(
	ctx context.Context, client, rawToken, rawProof, authenticatorCode string,
) (identity.IssuedToken, error) {
	invitation, err := s.lookup(ctx, client, rawToken)
	if err != nil {
		return identity.IssuedToken{}, err
	}
	if err := s.verifyProof(ctx, client, invitation, rawProof); err != nil {
		return identity.IssuedToken{}, err
	}
	if invitation.Staged == nil {
		return identity.IssuedToken{}, ErrAccountNotSetUp
	}
	var step int64
	if invitation.Staged.SealedSecret != nil {
		if step, err = s.matchAuthenticator(ctx, client, invitation, authenticatorCode); err != nil {
			return identity.IssuedToken{}, err
		}
	}
	acceptance, err := s.acceptance(invitation, step)
	if err != nil {
		return identity.IssuedToken{}, err
	}
	if err := s.store(ctx, acceptance); err != nil {
		return identity.IssuedToken{}, err
	}
	session, err := s.Sessions.StartSession(ctx, invitation.UserID)
	if err != nil {
		return identity.IssuedToken{}, fmt.Errorf("start session: %w", err)
	}
	return session, nil
}

func (s *Service) store(ctx context.Context, acceptance Acceptance) error {
	err := s.Acceptor.AcceptInvitation(ctx, acceptance)
	if errors.Is(err, identity.ErrNotFound) {
		return ErrInvitationUnavailable
	}
	if err != nil {
		return fmt.Errorf("accept invitation: %w", err)
	}
	return nil
}

func (s *Service) matchAuthenticator(
	ctx context.Context, client string, invitation StoredInvitation, code string,
) (int64, error) {
	secret, err := s.Opener.Open(invitation.Staged.SealedSecret, []byte(invitation.UserID))
	if err != nil {
		return 0, fmt.Errorf("open authenticator secret: %w", err)
	}
	step, matched := totp.Match(secret, code, s.Clock.Now(), 0)
	if !matched {
		return 0, s.countFailure(ctx, client, ErrAuthenticatorCodeInvalid)
	}
	return step, nil
}

func (s *Service) acceptance(invitation StoredInvitation, step int64) (Acceptance, error) {
	ids, err := s.newIDs(3)
	if err != nil {
		return Acceptance{}, err
	}
	now := s.Clock.Now()
	staged := invitation.Staged
	membershipRole, assignment := invitation.Role, (*NewAssignment)(nil)
	if invitation.DepartmentID != "" {
		membershipRole = ""
		assignment = &NewAssignment{ID: ids[2], Department: invitation.DepartmentID, Role: invitation.Role}
	}
	return Acceptance{
		InvitationID:   invitation.ID,
		OrganizationID: invitation.OrganizationID,
		AcceptedAt:     now,
		User: NewUser{
			ID: invitation.UserID, Email: invitation.Email, PasswordHash: staged.PasswordHash,
			SealedSecret: staged.SealedSecret, LastSecondFactorStep: step,
		},
		Membership: NewMembership{
			ID: MembershipID(ids[0]), Role: membershipRole, Name: staged.Name, JobTitle: staged.JobTitle,
		},
		Assignment:  assignment,
		Appointment: invitation.Appointment,
		Record: audit.Record{
			ID: ids[1], Actor: invitation.UserID, Action: audit.ActionInvitationAccepted,
			OrganizationID: string(invitation.OrganizationID), OccurredAt: now,
		},
	}, nil
}

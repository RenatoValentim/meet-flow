package directory

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const invitationLinkPath = "/invitations/"

// InviteFirstAdmin invites the person at rawEmail to be the first Organization Admin of a Pending
// Organization, on behalf of actor, and emails them the link. It returns
// organizations.ErrPlatformAdminRequired unless actor is a Platform Admin, identity.ErrInvalidEmail,
// ErrPlatformAdminCannotHoldMembership, ErrOrganizationNotFound, ErrOrganizationNotPending, or
// ErrInvitationStillValid.
func (s *Service) InviteFirstAdmin(
	ctx context.Context, actor identity.UserID, organization organizations.ID, rawEmail string,
) (InvitationSent, error) {
	email, err := s.checkInvitee(ctx, actor, rawEmail)
	if err != nil {
		return InvitationSent{}, err
	}
	if _, err := uuid.Parse(string(organization)); err != nil {
		return InvitationSent{}, ErrOrganizationNotFound
	}
	token, invitation, record, err := s.prepare(actor, organization, email)
	if err != nil {
		return InvitationSent{}, err
	}
	if err := s.Issuer.CreateFirstAdminInvitation(ctx, invitation, record); err != nil {
		return InvitationSent{}, fmt.Errorf("store invitation: %w", err)
	}
	message := InvitationMessage{To: email, Link: s.BaseURL + invitationLinkPath + string(token), ExpiresAt: invitation.ExpiresAt}
	if err := s.Mailer.SendInvitation(ctx, message); err != nil {
		revokeErr := s.Issuer.RevokeInvitation(ctx, invitation.ID)
		return InvitationSent{}, errors.Join(fmt.Errorf("send invitation: %w", err), revokeErr)
	}
	return InvitationSent{ID: invitation.ID, ExpiresAt: invitation.ExpiresAt}, nil
}

func (s *Service) checkInvitee(ctx context.Context, actor identity.UserID, rawEmail string) (identity.Email, error) {
	admin, err := s.Admins.IsPlatformAdmin(ctx, actor)
	if err != nil {
		return "", fmt.Errorf("check platform admin: %w", err)
	}
	if !admin {
		return "", organizations.ErrPlatformAdminRequired
	}
	email, err := identity.ParseEmail(rawEmail)
	if err != nil {
		return "", ErrInvalidInviteeEmail
	}
	isAdminEmail, err := s.Admins.IsPlatformAdminEmail(ctx, email)
	if err != nil {
		return "", fmt.Errorf("check invitee: %w", err)
	}
	if isAdminEmail {
		return "", ErrPlatformAdminCannotHoldMembership
	}
	return email, nil
}

func (s *Service) prepare(
	actor identity.UserID, organization organizations.ID, email identity.Email,
) (identity.Token, NewInvitation, audit.Record, error) {
	token, err := identity.GenerateToken(s.Randomness)
	if err != nil {
		return "", NewInvitation{}, audit.Record{}, err
	}
	ids, err := s.newIDs(3)
	if err != nil {
		return "", NewInvitation{}, audit.Record{}, err
	}
	now := s.Clock.Now()
	invitation := NewInvitation{
		ID: InvitationID(ids[0]), OrganizationID: organization, Email: email, Role: RoleOrganizationAdmin,
		TokenHash: token.Hash(), UserID: identity.UserID(ids[1]), InvitedBy: actor,
		CreatedAt: now, ExpiresAt: now.Add(invitationLifetime),
	}
	record := audit.Record{
		ID: ids[2], Actor: actor, Action: audit.ActionOrganizationAdminInvited,
		OrganizationID: string(organization), OccurredAt: now,
	}
	return token, invitation, record, nil
}

func (s *Service) newIDs(count int) ([]string, error) {
	ids := make([]string, count)
	for i := range ids {
		id, err := uuid.NewRandomFromReader(s.Randomness)
		if err != nil {
			return nil, fmt.Errorf("generate identifier: %w", err)
		}
		ids[i] = id.String()
	}
	return ids, nil
}

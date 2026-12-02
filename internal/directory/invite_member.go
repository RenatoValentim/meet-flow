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

// MemberInvitationInput is what an Organization Admin supplies to invite a person to a Department.
type MemberInvitationInput struct {
	Email      string
	Department string
	Role       string
}

// MemberInvitations stores the Invitations Organization Admins send within their Organization.
type MemberInvitations interface {
	// CreateMemberInvitation atomically stores the Invitation and its Audit Record. It returns
	// organizations.ErrDepartmentNotFound unless the Department belongs to the Invitation's
	// Organization.
	CreateMemberInvitation(ctx context.Context, invitation NewInvitation, record audit.Record) error
	// RevokePendingInvitation atomically revokes the pending Invitation id of the Organization and
	// stores the Audit Record. It returns ErrInvitationNotFound when no such pending Invitation exists.
	RevokePendingInvitation(ctx context.Context, organization organizations.ID, id InvitationID, record audit.Record) error
}

// InviteMember invites a person to a Department of Organization id with a Department role, on
// behalf of member, and emails them the link. An Organization Admin invites to any Department with
// any Department role; a Department Manager only to their own, as Collaborator or Department
// Reader. It returns ErrAccessDenied, ErrInvalidInviteeEmail, ErrInvalidDepartmentRole,
// organizations.ErrDepartmentNotFound, or ErrPlatformAdminCannotHoldMembership.
func (s *Service) InviteMember(
	ctx context.Context, member organizations.Member, id organizations.ID, input MemberInvitationInput,
) (InvitationSent, error) {
	email, role, department, err := s.parseMemberInvitation(ctx, input)
	if err != nil {
		return InvitationSent{}, err
	}
	request := AccessRequest{Action: ActionInvite, Department: department, Role: role}
	if err := s.authorizeAccess(ctx, member, id, request); err != nil {
		return InvitationSent{}, err
	}
	if err := s.checkInvitationLimits(ctx, member.User, id); err != nil {
		return InvitationSent{}, err
	}
	token, invitation, record, err := s.prepare(member.User, id, email)
	if err != nil {
		return InvitationSent{}, err
	}
	invitation.Role, invitation.DepartmentID, record.Action = role, department, audit.ActionMemberInvited
	if err := s.Members.CreateMemberInvitation(ctx, invitation, record); err != nil {
		return InvitationSent{}, fmt.Errorf("store invitation: %w", err)
	}
	if err := s.countInvitation(ctx, member.User, id); err != nil {
		return InvitationSent{}, err
	}
	return s.deliver(ctx, token, invitation)
}

func (s *Service) parseMemberInvitation(
	ctx context.Context, input MemberInvitationInput,
) (identity.Email, Role, organizations.DepartmentID, error) {
	email, err := identity.ParseEmail(input.Email)
	if err != nil {
		return "", "", "", ErrInvalidInviteeEmail
	}
	role, err := ParseDepartmentRole(input.Role)
	if err != nil {
		return "", "", "", err
	}
	department, err := organizations.ParseDepartmentID(input.Department)
	if err != nil {
		return "", "", "", err
	}
	isAdminEmail, err := s.Admins.IsPlatformAdminEmail(ctx, email)
	if err != nil {
		return "", "", "", fmt.Errorf("check invitee: %w", err)
	}
	if isAdminEmail {
		return "", "", "", ErrPlatformAdminCannotHoldMembership
	}
	return email, role, department, nil
}

func (s *Service) deliver(ctx context.Context, token identity.Token, invitation NewInvitation) (InvitationSent, error) {
	message := InvitationMessage{To: invitation.Email, Link: s.BaseURL + invitationLinkPath + string(token), ExpiresAt: invitation.ExpiresAt}
	if err := s.Mailer.SendInvitation(ctx, message); err != nil {
		revokeErr := s.Issuer.RevokeInvitation(ctx, invitation.ID)
		return InvitationSent{}, errors.Join(fmt.Errorf("send invitation: %w", err), revokeErr)
	}
	return InvitationSent{ID: invitation.ID, ExpiresAt: invitation.ExpiresAt}, nil
}

// RevokeMemberInvitation revokes the pending Invitation raw of Organization id on behalf of member,
// so it grants nothing. It returns the errors of organizations.RequireOrganizationAdmin, or
// ErrInvitationNotFound.
func (s *Service) RevokeMemberInvitation(ctx context.Context, member organizations.Member, id organizations.ID, raw string) error {
	if err := organizations.RequireOrganizationAdmin(ctx, s.OrganizationAdmins, member, id); err != nil {
		return err
	}
	invitation, err := uuid.Parse(raw)
	if err != nil || invitation.String() != raw {
		return ErrInvitationNotFound
	}
	ids, err := s.newIDs(1)
	if err != nil {
		return err
	}
	record := audit.Record{ID: ids[0], Actor: member.User, Action: audit.ActionInvitationRevoked,
		OrganizationID: string(id), OccurredAt: s.Clock.Now()}
	if err := s.Members.RevokePendingInvitation(ctx, id, InvitationID(raw), record); err != nil {
		return fmt.Errorf("revoke invitation: %w", err)
	}
	return nil
}

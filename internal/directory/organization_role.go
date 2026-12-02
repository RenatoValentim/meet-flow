package directory

import (
	"context"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const recentSecondFactor = 15 * time.Minute

// OrganizationRoles changes Organization roles and reads Audit Records within the active Organization.
type OrganizationRoles interface {
	// SetOrganizationRole gives the open Membership role, or no Organization role when role is empty,
	// with record. It returns ErrMembershipNotFound or ErrAuditorHoldsNoDepartment.
	SetOrganizationRole(ctx context.Context, organization organizations.ID, membership MembershipID, role Role, record audit.Record) error
	// OrganizationAuditRecords returns the Organization's Audit Records, oldest first.
	OrganizationAuditRecords(ctx context.Context, organization organizations.ID) ([]audit.Record, error)
}

// ParseOrganizationRole returns raw as an Organization role, or the empty Role for none. It returns
// ErrInvalidOrganizationRole for any other value.
func ParseOrganizationRole(raw string) (Role, error) {
	role := Role(raw)
	switch role {
	case "", RoleOrganizationAdmin, RoleOrganizationAuditor:
		return role, nil
	default:
		return "", ErrInvalidOrganizationRole
	}
}

// ChangeOrganizationRole grants Organization Admin or Organization Auditor to a Membership of
// Organization id, or removes its Organization role, on behalf of an Organization Admin whose second
// factor is recent. It returns the errors of organizations.RequireOrganizationAdmin,
// ErrRecentSecondFactorRequired, ErrInvalidOrganizationRole, ErrMembershipNotFound, or
// ErrAuditorHoldsNoDepartment.
func (s *Service) ChangeOrganizationRole(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMembership, rawRole string,
) (Role, error) {
	if err := organizations.RequireOrganizationAdmin(ctx, s.OrganizationAdmins, member, id); err != nil {
		return "", err
	}
	if s.Clock.Now().Sub(member.SecondFactorAt) > recentSecondFactor {
		return "", ErrRecentSecondFactorRequired
	}
	role, err := ParseOrganizationRole(rawRole)
	if err != nil {
		return "", err
	}
	membership, err := parseMembershipID(rawMembership)
	if err != nil {
		return "", err
	}
	ids, err := s.newIDs(1)
	if err != nil {
		return "", err
	}
	record := audit.Record{ID: ids[0], Actor: member.User, Action: audit.ActionOrganizationRoleChanged,
		OrganizationID: string(id), OccurredAt: s.Clock.Now()}
	if err := s.Roles.SetOrganizationRole(ctx, id, membership, role, record); err != nil {
		return "", fmt.Errorf("set organization role: %w", err)
	}
	return role, nil
}

// AuditRecords returns the Audit Records of Organization id, oldest first, to its Organization Admins
// and Organization Auditors. It returns ErrAccessDenied to anyone else.
func (s *Service) AuditRecords(ctx context.Context, member organizations.Member, id organizations.ID) ([]audit.Record, error) {
	if member.Organization == "" {
		return nil, organizations.ErrActiveOrganizationRequired
	}
	if id != member.Organization {
		return nil, organizations.ErrNotFound
	}
	actor, err := s.Actors.ActorOf(ctx, member)
	if err != nil {
		return nil, fmt.Errorf("read actor: %w", err)
	}
	if !actor.OrganizationAdmin && !actor.OrganizationAuditor {
		return nil, ErrAccessDenied
	}
	records, err := s.Roles.OrganizationAuditRecords(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read audit records: %w", err)
	}
	return records, nil
}

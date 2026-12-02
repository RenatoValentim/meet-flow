package directory

import (
	"context"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// MembershipStatus is the lifecycle state of a Membership.
type MembershipStatus string

// MembershipActive can work in its Organization.
const MembershipActive MembershipStatus = "active"

// MembershipSuspended has no access for now and keeps its Department Assignments.
const MembershipSuspended MembershipStatus = "suspended"

// MembershipEnded has no access, permanently.
const MembershipEnded MembershipStatus = "ended"

// MembershipLifecycle changes the status and end date of Memberships within the active Organization.
type MembershipLifecycle interface {
	// SetMembershipStatus moves the Membership to status if its current status is one of from, with
	// record. It returns ErrMembershipNotFound, ErrMembershipEnded when it already ended, or
	// ErrMembershipStatusUnchanged when it is already in status.
	SetMembershipStatus(
		ctx context.Context, organization organizations.ID, membership MembershipID, status MembershipStatus,
		from []MembershipStatus, record audit.Record,
	) error
	// SetMembershipEndDate sets or clears the end date of an open Membership with record. It returns
	// ErrMembershipNotFound or ErrMembershipEnded.
	SetMembershipEndDate(
		ctx context.Context, organization organizations.ID, membership MembershipID, endsAt *time.Time, record audit.Record,
	) error
}

type statusChange struct {
	from   []MembershipStatus
	action audit.Action
}

func statusChanges() map[MembershipStatus]statusChange {
	return map[MembershipStatus]statusChange{
		MembershipSuspended: {[]MembershipStatus{MembershipActive}, audit.ActionMembershipSuspended},
		MembershipActive:    {[]MembershipStatus{MembershipSuspended}, audit.ActionMembershipReactivated},
		MembershipEnded:     {[]MembershipStatus{MembershipActive, MembershipSuspended}, audit.ActionMembershipEnded},
	}
}

// ChangeMembershipStatus suspends, reactivates, or ends a Membership of Organization id on behalf of
// an Organization Admin. Ending is permanent. It returns the errors of
// organizations.RequireOrganizationAdmin, ErrInvalidMembershipStatus, ErrMembershipNotFound, or
// ErrMembershipEnded.
func (s *Service) ChangeMembershipStatus(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMembership, rawStatus string,
) (MembershipStatus, error) {
	if err := organizations.RequireOrganizationAdmin(ctx, s.OrganizationAdmins, member, id); err != nil {
		return "", err
	}
	status := MembershipStatus(rawStatus)
	change, known := statusChanges()[status]
	if !known {
		return "", ErrInvalidMembershipStatus
	}
	membership, err := parseMembershipID(rawMembership)
	if err != nil {
		return "", err
	}
	record, err := s.adminRecord(member, id, change.action)
	if err != nil {
		return "", err
	}
	if err := s.Lifecycle.SetMembershipStatus(ctx, id, membership, status, change.from, record); err != nil {
		return "", fmt.Errorf("set membership status: %w", err)
	}
	return status, nil
}

// SetMembershipEndDate sets the instant a Membership of Organization id ends by itself, or clears it
// when endsAt is nil, on behalf of an Organization Admin. It returns the errors of
// organizations.RequireOrganizationAdmin, ErrInvalidEndDate unless endsAt is in the future,
// ErrMembershipNotFound, or ErrMembershipEnded.
func (s *Service) SetMembershipEndDate(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMembership string, endsAt *time.Time,
) error {
	if err := organizations.RequireOrganizationAdmin(ctx, s.OrganizationAdmins, member, id); err != nil {
		return err
	}
	if endsAt != nil && !endsAt.After(s.Clock.Now()) {
		return ErrInvalidEndDate
	}
	membership, err := parseMembershipID(rawMembership)
	if err != nil {
		return err
	}
	record, err := s.adminRecord(member, id, audit.ActionMembershipEndDateSet)
	if err != nil {
		return err
	}
	if err := s.Lifecycle.SetMembershipEndDate(ctx, id, membership, endsAt, record); err != nil {
		return fmt.Errorf("set membership end date: %w", err)
	}
	return nil
}

func (s *Service) adminRecord(member organizations.Member, id organizations.ID, action audit.Action) (audit.Record, error) {
	ids, err := s.newIDs(1)
	if err != nil {
		return audit.Record{}, err
	}
	return audit.Record{ID: ids[0], Actor: member.User, Action: action, OrganizationID: string(id), OccurredAt: s.Clock.Now()}, nil
}

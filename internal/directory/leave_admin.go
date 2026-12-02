package directory

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// LeaveAdmin lets an Organization Admin give up the role at any time, optionally handing it to a
// successor, which needs a recent second factor. When no Organization Admin remains, the
// Organization Contact and nicfilms are told of the Admin Vacancy. It returns
// organizations.ErrActiveOrganizationRequired, organizations.ErrNotFound,
// organizations.ErrOrganizationAdminRequired, ErrRecentSecondFactorRequired, or ErrMembershipNotFound.
func (s *Service) LeaveAdmin(ctx context.Context, member organizations.Member, id organizations.ID, rawSuccessor string) error {
	if member.Organization == "" {
		return organizations.ErrActiveOrganizationRequired
	}
	if id != member.Organization {
		return organizations.ErrNotFound
	}
	departure := Departure{Organization: id, User: member.User, At: s.Clock.Now()}
	var err error
	if departure.Successor, err = s.parseSuccessor(member, rawSuccessor); err != nil {
		return err
	}
	if departure.Left, err = s.adminRecord(member, id, audit.ActionOrganizationAdminLeft); err != nil {
		return err
	}
	if departure.Granted, err = s.adminRecord(member, id, audit.ActionOrganizationRoleChanged); err != nil {
		return err
	}
	vacancy, err := s.Governance.LeaveAdmin(ctx, departure)
	if err != nil {
		return fmt.Errorf("leave admin: %w", err)
	}
	for _, recipient := range vacancy.Recipients {
		if err := s.Notices.SendVacancyNotice(ctx, VacancyMessage{To: recipient, Organization: vacancy.Organization}); err != nil {
			return fmt.Errorf("send vacancy notice: %w", err)
		}
	}
	return nil
}

func (s *Service) parseSuccessor(member organizations.Member, raw string) (MembershipID, error) {
	if raw == "" {
		return "", nil
	}
	if s.Clock.Now().Sub(member.SecondFactorAt) > recentSecondFactor {
		return "", ErrRecentSecondFactorRequired
	}
	return parseMembershipID(raw)
}

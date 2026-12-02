package directory

import (
	"context"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
)

func inviterRule() ratelimit.Rule {
	return ratelimit.Rule{Scope: "invitation_sent_inviter", Limit: 30, Window: time.Hour}
}

func organizationInvitationRule() ratelimit.Rule {
	return ratelimit.Rule{Scope: "invitation_sent_organization", Limit: 100, Window: 24 * time.Hour}
}

func (s *Service) checkInvitationLimits(ctx context.Context, inviter identity.UserID, organization organizations.ID) error {
	now := s.Clock.Now()
	if err := ratelimit.Check(ctx, s.Limiter, inviterRule(), string(inviter), now); err != nil {
		return err
	}
	return ratelimit.Check(ctx, s.Limiter, organizationInvitationRule(), string(organization), now)
}

func (s *Service) countInvitation(ctx context.Context, inviter identity.UserID, organization organizations.ID) error {
	now := s.Clock.Now()
	if err := ratelimit.Record(ctx, s.Limiter, inviterRule(), string(inviter), now); err != nil {
		return err
	}
	return ratelimit.Record(ctx, s.Limiter, organizationInvitationRule(), string(organization), now)
}

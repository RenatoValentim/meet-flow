package directory

import (
	"context"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

// InvitationView is what an invited person sees before accepting.
type InvitationView struct {
	OrganizationName string
	DepartmentName   string
	Role             Role
	InvitedBy        identity.Email
	ExpiresAt        time.Time
}

// ViewInvitation shows who invited, to which Organization, and with which role, consuming nothing.
// It returns ErrInvitationUnavailable, ErrInvitationExpired, or *TooManyAttemptsError.
func (s *Service) ViewInvitation(ctx context.Context, client, rawToken string) (InvitationView, error) {
	invitation, err := s.lookup(ctx, client, rawToken)
	if err != nil {
		return InvitationView{}, err
	}
	return InvitationView{
		OrganizationName: invitation.OrganizationName, DepartmentName: invitation.DepartmentName, Role: invitation.Role,
		InvitedBy: invitation.InvitedByEmail, ExpiresAt: invitation.ExpiresAt,
	}, nil
}

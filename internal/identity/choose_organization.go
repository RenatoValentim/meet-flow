package identity

import (
	"context"
	"fmt"
)

// ChooseOrganization makes the Organization the one the session works in. It returns
// ErrUnauthenticated when the token has no valid session and ErrNotFound when the User cannot work in
// that Organization, whether or not it exists.
func (s *Service) ChooseOrganization(ctx context.Context, rawToken, rawOrganization string) (CurrentSession, error) {
	session, err := s.Authenticate(ctx, rawToken)
	if err != nil {
		return CurrentSession{}, err
	}
	organization, err := ParseOrganizationID(rawOrganization)
	if err != nil {
		return CurrentSession{}, err
	}
	token := Token(rawToken)
	chosen, err := s.Sessions.SetActiveOrganization(ctx, token.Hash(), session.UserID, organization, s.Clock.Now())
	if err != nil {
		return CurrentSession{}, fmt.Errorf("set active organization: %w", err)
	}
	if !chosen {
		return CurrentSession{}, ErrNotFound
	}
	session.ActiveOrganization = organization
	return session, nil
}

func (s *Service) startingOrganization(ctx context.Context, user UserID) (OrganizationID, bool, error) {
	admin, err := s.Access.IsPlatformAdmin(ctx, user)
	if err != nil {
		return "", false, fmt.Errorf("check platform admin: %w", err)
	}
	if admin {
		return "", true, nil
	}
	choices, err := s.Access.UsableOrganizations(ctx, user)
	if err != nil {
		return "", false, fmt.Errorf("list usable organizations: %w", err)
	}
	switch len(choices) {
	case 0:
		return "", false, ErrLoginAttemptEnded
	case 1:
		return choices[0].ID, false, nil
	}
	return "", false, nil
}

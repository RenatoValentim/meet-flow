package directory

import (
	"context"
	"errors"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/totp"
)

// ExistingLogin is the login an invited email already has.
type ExistingLogin struct {
	UserID           identity.UserID
	PasswordHash     string
	SealedSecret     []byte
	LastAcceptedStep int64
}

// LoginFinder finds the login of an email.
type LoginFinder interface {
	// FindLogin returns identity.ErrNotFound when the email has no login.
	FindLogin(ctx context.Context, email identity.Email) (ExistingLogin, error)
}

// LoginAcceptanceInput is what a person who already has a login provides to accept: the profile of
// the new Membership and their current password and authenticator code.
type LoginAcceptanceInput struct {
	Name     string
	JobTitle string
	Password string
	Code     string
}

// InvitedEmailHasLogin reports whether the invited email already has a login. It returns the
// errors of ViewInvitation.
func (s *Service) InvitedEmailHasLogin(ctx context.Context, client, rawToken string) (bool, error) {
	invitation, err := s.lookup(ctx, client, rawToken)
	if err != nil {
		return false, err
	}
	exists, err := s.Accounts.HasAccount(ctx, invitation.Email)
	if err != nil {
		return false, fmt.Errorf("check account: %w", err)
	}
	return exists, nil
}

// AcceptWithLogin finishes an Invitation for a person who already has a login, once their current
// password and second factor are proven, without changing that login. A person who uses email codes
// is proven by the Invitation's email code. It creates a new Membership with its own profile. It
// returns the errors of Accept, ErrExistingLoginRefused, or ErrAlreadyMember.
func (s *Service) AcceptWithLogin(ctx context.Context, client, rawToken, rawProof string, input LoginAcceptanceInput) error {
	invitation, err := s.lookup(ctx, client, rawToken)
	if err != nil {
		return err
	}
	if err := s.verifyProof(ctx, client, invitation, rawProof); err != nil {
		return err
	}
	name, title, err := parseMembershipProfile(input)
	if err != nil {
		return err
	}
	login, step, err := s.proveLogin(ctx, client, invitation.Email, input)
	if err != nil {
		return err
	}
	invitation.UserID = login.UserID
	invitation.Staged = &StagedCredentials{Name: name, JobTitle: title}
	acceptance, err := s.acceptance(invitation, step)
	if err != nil {
		return err
	}
	acceptance.User = NewUser{ID: login.UserID, Email: invitation.Email, LastSecondFactorStep: step, Existing: true}
	return s.store(ctx, acceptance)
}

func parseMembershipProfile(input LoginAcceptanceInput) (string, string, error) {
	name, err := parseName(input.Name)
	if err != nil {
		return "", "", err
	}
	title, err := parseJobTitle(input.JobTitle)
	return name, title, err
}

func (s *Service) proveLogin(
	ctx context.Context, client string, email identity.Email, input LoginAcceptanceInput,
) (ExistingLogin, int64, error) {
	login, err := s.Logins.FindLogin(ctx, email)
	if errors.Is(err, identity.ErrNotFound) {
		return ExistingLogin{}, 0, s.countFailure(ctx, client, ErrExistingLoginRefused)
	}
	if err != nil {
		return ExistingLogin{}, 0, fmt.Errorf("find login: %w", err)
	}
	matches, err := s.Hasher.Verify(ctx, login.PasswordHash, input.Password)
	if err != nil {
		return ExistingLogin{}, 0, fmt.Errorf("verify password: %w", err)
	}
	if !matches {
		return ExistingLogin{}, 0, s.countFailure(ctx, client, ErrExistingLoginRefused)
	}
	if login.SealedSecret == nil {
		return login, 0, nil
	}
	secret, err := s.Opener.Open(login.SealedSecret, []byte(login.UserID))
	if err != nil {
		return ExistingLogin{}, 0, fmt.Errorf("open authenticator secret: %w", err)
	}
	step, matched := totp.Match(secret, input.Code, s.Clock.Now(), login.LastAcceptedStep)
	if !matched {
		return ExistingLogin{}, 0, s.countFailure(ctx, client, ErrExistingLoginRefused)
	}
	return login, step, nil
}

package identity

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	adminHoldLength = 24 * time.Hour
	holdLinkPath    = "/admin-recovery-holds/"
)

// AdminMembership is an Organization where a User is an Organization Admin, with who must hear about
// an Admin Recovery Hold there.
type AdminMembership struct {
	Membership       string
	Organization     string
	OrganizationName string
	Notify           []Email
}

// HoldStart is an Admin Recovery Hold to store with its Audit Record.
type HoldStart struct {
	Token        TokenHash
	Membership   string
	Organization string
	User         UserID
	Until        time.Time
	RecordID     string
	At           time.Time
}

// HoldNoticeMessage tells another Organization Admin or the Organization Contact about an Admin
// Recovery Hold and how to cancel it. It names only that Organization.
type HoldNoticeMessage struct {
	To           Email
	Organization string
	CancelLink   string
}

// AdminHolds withholds Organization Admin powers after a lost second factor is replaced.
type AdminHolds interface {
	// AdminMemberships returns every Organization where user holds an active Organization Admin
	// Membership, with the Organization Contact in effect at now.
	AdminMemberships(ctx context.Context, user UserID, now time.Time) ([]AdminMembership, error)
	// StartHold stores the hold and its Audit Record.
	StartHold(ctx context.Context, hold HoldStart) error
}

func (s *Service) startAdminHolds(ctx context.Context, user UserID) ([]HoldNoticeMessage, error) {
	now := s.Clock.Now()
	memberships, err := s.Holds.AdminMemberships(ctx, user, now)
	if err != nil {
		return nil, fmt.Errorf("read admin memberships: %w", err)
	}
	var notices []HoldNoticeMessage
	for _, membership := range memberships {
		token, err := GenerateToken(s.Randomness)
		if err != nil {
			return nil, err
		}
		recordID, err := uuid.NewRandomFromReader(s.Randomness)
		if err != nil {
			return nil, fmt.Errorf("generate audit record id: %w", err)
		}
		hold := HoldStart{Token: token.Hash(), Membership: membership.Membership, Organization: membership.Organization,
			User: user, Until: now.Add(adminHoldLength), RecordID: recordID.String(), At: now}
		if err := s.Holds.StartHold(ctx, hold); err != nil {
			return nil, fmt.Errorf("start admin recovery hold: %w", err)
		}
		for _, recipient := range membership.Notify {
			notices = append(notices, HoldNoticeMessage{
				To: recipient, Organization: membership.OrganizationName, CancelLink: s.BaseURL + holdLinkPath + string(token),
			})
		}
	}
	return notices, nil
}

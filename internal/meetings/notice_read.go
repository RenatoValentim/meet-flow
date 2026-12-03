package meetings

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// InEffect returns the Recording Notice in effect for Organization id: its latest version, or else the
// platform default. It returns ErrNoticeAccessDenied unless member may create meetings in some
// Department, organizations.ErrNotFound unless id is member's active Organization, or
// ErrNoticeNotFound.
func (s *NoticeService) InEffect(ctx context.Context, member organizations.Member, id organizations.ID) (Notice, error) {
	if member.Organization == "" {
		return Notice{}, organizations.ErrActiveOrganizationRequired
	}
	if id != member.Organization {
		return Notice{}, organizations.ErrNotFound
	}
	actor, err := s.Actors.MeetingActor(ctx, member)
	if err != nil {
		return Notice{}, fmt.Errorf("read actor: %w", err)
	}
	if !createsMeetingsSomewhere(actor) {
		return Notice{}, ErrNoticeAccessDenied
	}
	notice, err := s.Store.NoticeInEffect(ctx, id)
	if err != nil {
		return Notice{}, fmt.Errorf("read notice in effect: %w", err)
	}
	return notice, nil
}

func createsMeetingsSomewhere(actor Actor) bool {
	for department := range actor.Departments {
		if Allows(actor, AccessRequest{Action: ActionCreate, Department: department}) {
			return true
		}
	}
	return false
}

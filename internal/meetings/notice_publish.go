package meetings

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const maxNoticeLength = 20000

func parseNotice(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if text == "" || utf8.RuneCountInString(text) > maxNoticeLength {
		return "", ErrInvalidNotice
	}
	return text, nil
}

// PublishPlatform publishes text as a new version of the platform's default Recording Notice on behalf
// of actor, and records it. It returns organizations.ErrPlatformAdminRequired unless actor is a
// Platform Admin, or ErrInvalidNotice.
func (s *NoticeService) PublishPlatform(ctx context.Context, actor identity.UserID, text string) (Notice, error) {
	allowed, err := s.PlatformAdmins.IsPlatformAdmin(ctx, actor)
	if err != nil {
		return Notice{}, fmt.Errorf("check platform admin: %w", err)
	}
	if !allowed {
		return Notice{}, organizations.ErrPlatformAdminRequired
	}
	notice, record, err := s.prepare(text, audit.ActionDefaultRecordingNoticePublished, organizations.Member{User: actor}, "")
	if err != nil {
		return Notice{}, err
	}
	published, err := s.Store.PublishPlatformNotice(ctx, notice, record)
	if err != nil {
		return Notice{}, fmt.Errorf("publish platform notice: %w", err)
	}
	return published, nil
}

// PublishOrganization publishes text as a new version of the Recording Notice of Organization id on
// behalf of member, and records it. It returns the errors of organizations.RequireOrganizationAdmin,
// or ErrInvalidNotice.
func (s *NoticeService) PublishOrganization(
	ctx context.Context, member organizations.Member, id organizations.ID, text string,
) (Notice, error) {
	if err := organizations.RequireOrganizationAdmin(ctx, s.OrganizationAdmins, member, id); err != nil {
		return Notice{}, err
	}
	notice, record, err := s.prepare(text, audit.ActionRecordingNoticePublished, member, id)
	if err != nil {
		return Notice{}, err
	}
	published, err := s.Store.PublishOrganizationNotice(ctx, notice, record)
	if err != nil {
		return Notice{}, fmt.Errorf("publish organization notice: %w", err)
	}
	return published, nil
}

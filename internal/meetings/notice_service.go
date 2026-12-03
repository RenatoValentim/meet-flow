package meetings

import (
	"context"
	"fmt"
	"io"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// NoticeStore keeps Recording Notice versions. Published versions are never changed or deleted.
type NoticeStore interface {
	// PublishPlatformNotice stores notice as the next version of the platform default, with record.
	PublishPlatformNotice(ctx context.Context, notice NewNotice, record audit.Record) (Notice, error)
	// PublishOrganizationNotice stores notice as the next version of its Organization's notice, with
	// record, within the scope of that Organization.
	PublishOrganizationNotice(ctx context.Context, notice NewNotice, record audit.Record) (Notice, error)
	// NoticeInEffect returns the latest version of the Organization's notice, or else the latest
	// version of the platform default. It returns ErrNoticeNotFound when there is neither.
	NoticeInEffect(ctx context.Context, organization organizations.ID) (Notice, error)
}

// NoticeDependencies are the collaborators of a NoticeService.
type NoticeDependencies struct {
	Clock              Clock
	Randomness         io.Reader
	PlatformAdmins     organizations.PlatformAdmins
	OrganizationAdmins organizations.OrganizationAdmins
	Actors             ActorReader
	Store              NoticeStore
}

// NoticeService publishes and reads Recording Notices.
type NoticeService struct {
	NoticeDependencies
}

// NewNoticeService returns a NoticeService that uses dependencies.
func NewNoticeService(dependencies NoticeDependencies) *NoticeService {
	return &NoticeService{NoticeDependencies: dependencies}
}

func (s *NoticeService) newID() (string, error) {
	id, err := uuid.NewRandomFromReader(s.Randomness)
	if err != nil {
		return "", fmt.Errorf("generate identifier: %w", err)
	}
	return id.String(), nil
}

func (s *NoticeService) prepare(
	text string, action audit.Action, actor organizations.Member, organization organizations.ID,
) (NewNotice, audit.Record, error) {
	parsed, err := parseNotice(text)
	if err != nil {
		return NewNotice{}, audit.Record{}, err
	}
	noticeID, err := s.newID()
	if err != nil {
		return NewNotice{}, audit.Record{}, err
	}
	recordID, err := s.newID()
	if err != nil {
		return NewNotice{}, audit.Record{}, err
	}
	now := s.Clock.Now()
	notice := NewNotice{ID: NoticeID(noticeID), Organization: organization, Text: parsed, PublishedBy: actor.User, PublishedAt: now}
	record := audit.Record{ID: recordID, Actor: actor.User, Action: action, OrganizationID: string(organization), OccurredAt: now}
	return notice, record, nil
}

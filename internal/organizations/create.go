package organizations

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

// Clock tells the current time.
type Clock interface {
	Now() time.Time
}

// OrganizationStore persists Organizations and the Audit Records of platform actions.
type OrganizationStore interface {
	// CreateOrganization atomically stores a new Organization and the Audit Record of its creation.
	CreateOrganization(ctx context.Context, organization Organization, record audit.Record) error
	// PlatformAuditRecords returns the Audit Records whose actor is the User, oldest first.
	PlatformAuditRecords(ctx context.Context, actor identity.UserID) ([]audit.Record, error)
}

// PlatformAdmins tells who is a Platform Admin.
type PlatformAdmins interface {
	// IsPlatformAdmin reports whether the User is a Platform Admin.
	IsPlatformAdmin(ctx context.Context, user identity.UserID) (bool, error)
}

// Dependencies are the collaborators of a Service.
type Dependencies struct {
	Clock      Clock
	Randomness io.Reader
	Admins     PlatformAdmins
	Store      OrganizationStore
	Statuses   OrganizationStatuses
}

// Service runs the Organization operations of Platform Admins.
type Service struct {
	Dependencies
}

// NewService returns a Service that uses dependencies.
func NewService(dependencies Dependencies) *Service {
	return &Service{Dependencies: dependencies}
}

// Create makes a Pending Organization from input on behalf of actor, records the action in an Audit
// Record, and returns the Organization. It returns ErrPlatformAdminRequired unless actor is a
// Platform Admin.
func (s *Service) Create(ctx context.Context, actor identity.UserID, input NewOrganization) (Organization, error) {
	if err := s.requirePlatformAdmin(ctx, actor); err != nil {
		return Organization{}, err
	}
	name, err := parseName(input.Name)
	if err != nil {
		return Organization{}, err
	}
	timeZone, err := parseTimeZone(input.TimeZone)
	if err != nil {
		return Organization{}, err
	}
	contact, err := identity.ParseEmail(input.ContactEmail)
	if err != nil {
		return Organization{}, err
	}
	organization := Organization{Name: name, TimeZone: timeZone, ContactEmail: contact, Status: StatusPending}
	record, err := s.stamp(&organization, actor)
	if err != nil {
		return Organization{}, err
	}
	if err := s.Store.CreateOrganization(ctx, organization, record); err != nil {
		return Organization{}, fmt.Errorf("store organization: %w", err)
	}
	return organization, nil
}

func (s *Service) newRecordID() (string, error) {
	id, err := uuid.NewRandomFromReader(s.Randomness)
	if err != nil {
		return "", fmt.Errorf("generate audit record id: %w", err)
	}
	return id.String(), nil
}

func (s *Service) stamp(organization *Organization, actor identity.UserID) (audit.Record, error) {
	organizationID, err := uuid.NewRandomFromReader(s.Randomness)
	if err != nil {
		return audit.Record{}, fmt.Errorf("generate organization id: %w", err)
	}
	recordID, err := uuid.NewRandomFromReader(s.Randomness)
	if err != nil {
		return audit.Record{}, fmt.Errorf("generate audit record id: %w", err)
	}
	now := s.Clock.Now()
	organization.ID = ID(organizationID.String())
	organization.CreatedAt = now
	return audit.Record{
		ID:             recordID.String(),
		Actor:          actor,
		Action:         audit.ActionOrganizationCreated,
		OrganizationID: string(organization.ID),
		OccurredAt:     now,
	}, nil
}

// PlatformAuditRecords returns the Audit Records of actor's own platform actions, oldest first. It
// returns ErrPlatformAdminRequired unless actor is a Platform Admin.
func (s *Service) PlatformAuditRecords(ctx context.Context, actor identity.UserID) ([]audit.Record, error) {
	if err := s.requirePlatformAdmin(ctx, actor); err != nil {
		return nil, err
	}
	records, err := s.Store.PlatformAuditRecords(ctx, actor)
	if err != nil {
		return nil, fmt.Errorf("read audit records: %w", err)
	}
	return records, nil
}

func (s *Service) requirePlatformAdmin(ctx context.Context, actor identity.UserID) error {
	admin, err := s.Admins.IsPlatformAdmin(ctx, actor)
	if err != nil {
		return fmt.Errorf("check platform admin: %w", err)
	}
	if !admin {
		return ErrPlatformAdminRequired
	}
	return nil
}

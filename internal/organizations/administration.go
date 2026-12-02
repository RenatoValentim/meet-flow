package organizations

import (
	"context"
	"fmt"
	"io"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

// Member is a User working in their active Organization. Organization is empty when the session
// has not chosen one.
type Member struct {
	User         identity.UserID
	Organization ID
}

// AdministrationStore persists the settings and Departments of the active Organization. Each
// change is stored atomically with its Audit Record.
type AdministrationStore interface {
	// IsOrganizationAdmin reports whether member holds an active Organization Admin Membership in
	// member's Organization.
	IsOrganizationAdmin(ctx context.Context, member Member) (bool, error)
	// ChangeSettings stores settings of Organization id and returns the changed Organization.
	ChangeSettings(ctx context.Context, id ID, settings Settings, record audit.Record) (Organization, error)
	// CreateDepartment returns ErrDepartmentNameTaken when the name is already in use.
	CreateDepartment(ctx context.Context, department Department, record audit.Record) error
	// ChangeDepartment returns ErrDepartmentNotFound when the Department is not visible from its
	// Organization, and ErrDepartmentNameTaken when the name is already in use.
	ChangeDepartment(ctx context.Context, department Department, record audit.Record) error
	// Departments returns the Departments of organization ordered by name.
	Departments(ctx context.Context, organization ID) ([]Department, error)
}

// AdministrationDependencies are the collaborators of an Administration.
type AdministrationDependencies struct {
	Clock      Clock
	Randomness io.Reader
	Store      AdministrationStore
}

// Administration runs the operations of Organization Admins on their active Organization.
type Administration struct {
	AdministrationDependencies
}

// NewAdministration returns an Administration that uses dependencies.
func NewAdministration(dependencies AdministrationDependencies) *Administration {
	return &Administration{AdministrationDependencies: dependencies}
}

func (a *Administration) authorize(ctx context.Context, member Member, id ID) error {
	if member.Organization == "" {
		return ErrActiveOrganizationRequired
	}
	if id != member.Organization {
		return ErrNotFound
	}
	allowed, err := a.Store.IsOrganizationAdmin(ctx, member)
	if err != nil {
		return fmt.Errorf("check organization admin: %w", err)
	}
	if !allowed {
		return ErrOrganizationAdminRequired
	}
	return nil
}

func (a *Administration) newID() (string, error) {
	id, err := uuid.NewRandomFromReader(a.Randomness)
	if err != nil {
		return "", fmt.Errorf("generate identifier: %w", err)
	}
	return id.String(), nil
}

func (a *Administration) record(member Member, action audit.Action) (audit.Record, error) {
	id, err := a.newID()
	if err != nil {
		return audit.Record{}, err
	}
	return audit.Record{
		ID:             id,
		Actor:          member.User,
		Action:         action,
		OrganizationID: string(member.Organization),
		OccurredAt:     a.Clock.Now(),
	}, nil
}

// ChangeSettings changes the name and time zone of Organization id on behalf of member and records
// it. It returns ErrActiveOrganizationRequired, ErrNotFound unless id is member's active
// Organization, ErrOrganizationAdminRequired, ErrInvalidName, or ErrInvalidTimeZone.
func (a *Administration) ChangeSettings(ctx context.Context, member Member, id ID, input Settings) (Organization, error) {
	if err := a.authorize(ctx, member, id); err != nil {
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
	record, err := a.record(member, audit.ActionOrganizationSettingsChanged)
	if err != nil {
		return Organization{}, err
	}
	changed, err := a.Store.ChangeSettings(ctx, id, Settings{Name: name, TimeZone: timeZone}, record)
	if err != nil {
		return Organization{}, fmt.Errorf("change settings: %w", err)
	}
	return changed, nil
}

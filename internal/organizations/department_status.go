package organizations

import (
	"context"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
)

// DepartmentStatuses inactivates and reactivates Departments.
type DepartmentStatuses interface {
	// SetDepartmentStatus moves the Department to status with record. Inactivating ends its Department
	// Assignments and revokes its pending Invitations at now. It returns ErrDepartmentNotFound,
	// ErrDepartmentStatusUnchanged, or ErrDepartmentNameTaken when reactivating under a name in use.
	SetDepartmentStatus(ctx context.Context, department Department, now time.Time, record audit.Record) error
}

// ChangeDepartmentStatus inactivates a Department of Organization id, which loses its people and
// keeps its history, or reactivates it with no people, on behalf of member. It returns the access
// errors of ChangeSettings, ErrInvalidDepartmentStatus, ErrDepartmentNotFound,
// ErrDepartmentStatusUnchanged, or ErrDepartmentNameTaken.
func (a *Administration) ChangeDepartmentStatus(
	ctx context.Context, member Member, id ID, rawDepartment, rawStatus string,
) (DepartmentStatus, error) {
	if err := a.authorize(ctx, member, id); err != nil {
		return "", err
	}
	status := DepartmentStatus(rawStatus)
	action := map[DepartmentStatus]audit.Action{
		DepartmentInactive: audit.ActionDepartmentInactivated, DepartmentActive: audit.ActionDepartmentReactivated,
	}[status]
	if action == "" {
		return "", ErrInvalidDepartmentStatus
	}
	department, err := ParseDepartmentID(rawDepartment)
	if err != nil {
		return "", err
	}
	record, err := a.record(member, action)
	if err != nil {
		return "", err
	}
	target := Department{ID: department, Organization: id, Status: status}
	if err := a.Statuses.SetDepartmentStatus(ctx, target, a.Clock.Now(), record); err != nil {
		return "", fmt.Errorf("set department status: %w", err)
	}
	return status, nil
}

package organizations

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/audit"
)

// CreateDepartment creates a Department in Organization id on behalf of member and records it. It
// returns the errors of ChangeSettings for access, ErrInvalidDepartmentName,
// ErrInvalidDepartmentCode, or ErrDepartmentNameTaken.
func (a *Administration) CreateDepartment(ctx context.Context, member Member, id ID, input DepartmentInput) (Department, error) {
	if err := a.authorize(ctx, member, id); err != nil {
		return Department{}, err
	}
	departmentID, err := a.newID()
	if err != nil {
		return Department{}, err
	}
	return a.saveDepartment(ctx, member, DepartmentID(departmentID), input, audit.ActionDepartmentCreated,
		a.Store.CreateDepartment)
}

// ChangeDepartment changes the name and code of Department department in Organization id on behalf
// of member and records it. It returns the errors of CreateDepartment, and ErrDepartmentNotFound
// when the Department is not one of that Organization's.
func (a *Administration) ChangeDepartment(
	ctx context.Context, member Member, id ID, department string, input DepartmentInput,
) (Department, error) {
	if err := a.authorize(ctx, member, id); err != nil {
		return Department{}, err
	}
	departmentID, err := ParseDepartmentID(department)
	if err != nil {
		return Department{}, err
	}
	return a.saveDepartment(ctx, member, departmentID, input, audit.ActionDepartmentChanged, a.Store.ChangeDepartment)
}

func (a *Administration) saveDepartment(
	ctx context.Context, member Member, id DepartmentID, input DepartmentInput, action audit.Action,
	save func(ctx context.Context, department Department, record audit.Record) error,
) (Department, error) {
	parsed, err := parseDepartment(input)
	if err != nil {
		return Department{}, err
	}
	record, err := a.record(member, action)
	if err != nil {
		return Department{}, err
	}
	department := Department{ID: id, Organization: member.Organization, Name: parsed.Name, Code: parsed.Code, Status: DepartmentActive}
	if err := save(ctx, department, record); err != nil {
		return Department{}, fmt.Errorf("save department: %w", err)
	}
	return department, nil
}

// Departments returns the Departments of Organization id ordered by name. It returns the access
// errors of ChangeSettings.
func (a *Administration) Departments(ctx context.Context, member Member, id ID) ([]Department, error) {
	if err := a.authorize(ctx, member, id); err != nil {
		return nil, err
	}
	departments, err := a.Store.Departments(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list departments: %w", err)
	}
	return departments, nil
}

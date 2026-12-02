package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Departments returns the Departments of organization ordered by name. It reads only within the
// scope of that Organization.
func (s *Store) Departments(ctx context.Context, organization organizations.ID) ([]organizations.Department, error) {
	var departments []organizations.Department
	err := s.inScope(ctx, activeOrganizationScope(organization), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectDepartments)
		if err != nil {
			return err
		}
		departments, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (organizations.Department, error) {
			department := organizations.Department{Organization: organization}
			err := row.Scan((*string)(&department.ID), &department.Name, &department.Code, (*string)(&department.Status))
			return department, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list departments: %w", err)
	}
	return departments, nil
}

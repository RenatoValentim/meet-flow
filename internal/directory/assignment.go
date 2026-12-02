package directory

import "github.com/RenatoValentim/meet-flow/internal/organizations"

// NewAssignment is the Department Assignment created when a Department Invitation is accepted.
type NewAssignment struct {
	ID         string
	Department organizations.DepartmentID
	Role       Role
}

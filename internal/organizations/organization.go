// Package organizations owns the Organization lifecycle and the operations of Platform Admins.
package organizations

import (
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

// ID identifies an Organization. It is a random identifier and never changes.
type ID string

// Status is the lifecycle state of an Organization.
type Status string

// StatusPending marks an Organization that cannot be used until its first Organization Admin accepts.
const StatusPending Status = "pending"

// StatusActive marks an Organization in operation.
const StatusActive Status = "active"

// Organization is an independent licensed customer.
type Organization struct {
	ID           ID
	Name         string
	TimeZone     string
	ContactEmail identity.Email
	Status       Status
	CreatedAt    time.Time
}

// NewOrganization is the information a Platform Admin supplies to create an Organization.
type NewOrganization struct {
	Name         string
	TimeZone     string
	ContactEmail string
}

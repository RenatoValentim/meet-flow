package organizations

import (
	"context"
	"fmt"
)

// OrganizationReader reads one Organization within the scope of the active Organization.
type OrganizationReader interface {
	// FindOrganization returns ErrNotFound when no Organization with id is visible from active.
	FindOrganization(ctx context.Context, active, id ID) (Organization, error)
}

// Reader runs the Organization reads of Users working in an Organization.
type Reader struct {
	store OrganizationReader
}

// NewReader returns a Reader that uses store.
func NewReader(store OrganizationReader) *Reader {
	return &Reader{store: store}
}

// Find returns the Organization id as seen from the active Organization. It returns
// ErrActiveOrganizationRequired when no Organization is active, and ErrNotFound for any other
// Organization, whether or not it exists.
func (r *Reader) Find(ctx context.Context, active, id ID) (Organization, error) {
	if active == "" {
		return Organization{}, ErrActiveOrganizationRequired
	}
	if id != active {
		return Organization{}, ErrNotFound
	}
	organization, err := r.store.FindOrganization(ctx, active, id)
	if err != nil {
		return Organization{}, fmt.Errorf("find organization: %w", err)
	}
	return organization, nil
}

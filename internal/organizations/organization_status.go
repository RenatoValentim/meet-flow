package organizations

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

// StatusSuspended marks an Organization whose people have no access until it is reactivated.
const StatusSuspended Status = "suspended"

// OrganizationStatuses suspends and reactivates Organizations.
type OrganizationStatuses interface {
	// MoveOrganizationStatus moves Organization id from status from to status to with record. It
	// returns ErrNotFound, or ErrOrganizationStatusUnchanged when id is not in status from.
	MoveOrganizationStatus(ctx context.Context, id ID, from, to Status, record audit.Record) error
}

// ChangeStatus suspends an Active Organization, so its people lose access on their next request, or
// reactivates a Suspended one exactly as it was, on behalf of a Platform Admin. Nothing else changes.
// It returns ErrPlatformAdminRequired, ErrInvalidOrganizationStatus, ErrNotFound, or
// ErrOrganizationStatusUnchanged.
func (s *Service) ChangeStatus(ctx context.Context, actor identity.UserID, id ID, rawStatus string) (Status, error) {
	if err := s.requirePlatformAdmin(ctx, actor); err != nil {
		return "", err
	}
	to := Status(rawStatus)
	transitions := map[Status]struct {
		from   Status
		action audit.Action
	}{
		StatusSuspended: {StatusActive, audit.ActionOrganizationSuspended},
		StatusActive:    {StatusSuspended, audit.ActionOrganizationReactivated},
	}
	transition, known := transitions[to]
	if !known {
		return "", ErrInvalidOrganizationStatus
	}
	if !isCanonicalID(string(id)) {
		return "", ErrNotFound
	}
	recordID, err := s.newRecordID()
	if err != nil {
		return "", err
	}
	record := audit.Record{ID: recordID, Actor: actor, Action: transition.action, OrganizationID: string(id), OccurredAt: s.Clock.Now()}
	if err := s.Statuses.MoveOrganizationStatus(ctx, id, transition.from, to, record); err != nil {
		return "", fmt.Errorf("move organization status: %w", err)
	}
	return to, nil
}

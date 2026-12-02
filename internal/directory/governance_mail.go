package directory

import (
	"context"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

// VacancyMessage tells the Organization Contact or nicfilms that an Organization has no Organization
// Admin left.
type VacancyMessage struct {
	To           identity.Email
	Organization string
}

// AppointmentMessage asks the Organization Contact to confirm a new Organization Admin.
type AppointmentMessage struct {
	To           identity.Email
	Organization string
	Appointee    identity.Email
	Link         string
}

// ContactChangeMessage tells the current Organization Contact who replaces them and when.
type ContactChangeMessage struct {
	To           identity.Email
	Organization string
	NewContact   identity.Email
	EffectiveAt  time.Time
}

// GovernanceMailer delivers the notices about who administers an Organization.
type GovernanceMailer interface {
	SendVacancyNotice(ctx context.Context, message VacancyMessage) error
	SendAppointmentConfirmation(ctx context.Context, message AppointmentMessage) error
	SendContactChange(ctx context.Context, message ContactChangeMessage) error
}

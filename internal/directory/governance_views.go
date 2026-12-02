package directory

import (
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// AppointmentView is what the Organization Contact sees before confirming an Appointment.
type AppointmentView struct {
	Organization string
	Contact      identity.Email
	Email        identity.Email
}

// ContactChange schedules a new Organization Contact.
type ContactChange struct {
	Organization organizations.ID
	Email        identity.Email
	EffectiveAt  time.Time
	Record       audit.Record
}

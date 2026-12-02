package directory

import (
	"context"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// Departure is an Organization Admin leaving the role, with an optional successor.
type Departure struct {
	Organization organizations.ID
	User         identity.UserID
	Successor    MembershipID
	Left         audit.Record
	Granted      audit.Record
	At           time.Time
}

// Vacancy tells who must hear that an Organization has no Organization Admin left. It is empty when
// an Organization Admin remains.
type Vacancy struct {
	Organization string
	Recipients   []identity.Email
}

// Appointment is a request, confirmed by the Organization Contact, to invite a new Organization Admin.
type Appointment struct {
	Token        identity.TokenHash
	Organization organizations.ID
	Email        identity.Email
	RequestedBy  identity.UserID
	ExpiresAt    time.Time
	Record       audit.Record
}

// Governance keeps who administers an Organization and who confirms its new Organization Admins.
type Governance interface {
	// LeaveAdmin removes the User's Organization Admin role, grants it to the successor if any, and
	// returns the vacancy to announce. It returns organizations.ErrOrganizationAdminRequired or
	// ErrMembershipNotFound for an unusable successor.
	LeaveAdmin(ctx context.Context, departure Departure) (Vacancy, error)
	// CreateAppointment stores the Appointment for an Active Organization and returns what its
	// Organization Contact must see at now. It returns ErrOrganizationNotActive.
	CreateAppointment(ctx context.Context, appointment Appointment, now time.Time) (AppointmentView, error)
	// FindAppointment returns the unconfirmed, unexpired Appointment, or identity.ErrNotFound.
	FindAppointment(ctx context.Context, hash identity.TokenHash, now time.Time) (AppointmentView, error)
	// ConfirmAppointment atomically confirms it and stores the Organization Admin Invitation with its
	// Audit Record, taking the Organization and email from the Appointment. It returns
	// identity.ErrNotFound when the Appointment is unusable.
	ConfirmAppointment(ctx context.Context, hash identity.TokenHash, now time.Time, invitation NewInvitation, record audit.Record) (identity.Email, error)
	// ScheduleContactChange stores the change with its Audit Record and returns the current
	// Organization Contact at now. It returns organizations.ErrNotFound.
	ScheduleContactChange(ctx context.Context, change ContactChange, now time.Time) (AppointmentView, error)
}

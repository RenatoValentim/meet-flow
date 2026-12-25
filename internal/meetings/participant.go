package meetings

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	maxParticipantNameLength = 200
	maxParticipantRoleLength = 200

	// MaxParticipants is the number of participants one meeting holds.
	MaxParticipants = 100
)

// ParticipantID identifies a participant of a meeting. It is a random identifier and never changes.
type ParticipantID string

// Participant is a person invited to a meeting. An internal participant has a Membership, and its
// Name is the one of that Membership, filled in only when participants are listed.
// An external participant has a Name and an optional Role, and never has a login or access.
type Participant struct {
	ID         ParticipantID
	Membership directory.MembershipID
	Name       string
	Role       string
}

// ParticipantInput is what the Meeting Organizer supplies to add a participant: either Membership
// (internal), or Name with an optional Role (external).
type ParticipantInput struct {
	Membership string
	Name       string
	Role       string
}

// ParticipantStore keeps the participants of meetings within the active Organization.
type ParticipantStore interface {
	// AddParticipant adds participant to the meeting at createdAt and returns it with its identifier.
	// Adding an internal participant that is already there changes nothing and returns the existing
	// one. When the meeting is no longer Scheduled it also stores change, in the same transaction. It
	// returns ErrMeetingNotFound when the Organization has no such meeting, ErrParticipantNotFound when
	// an internal participant is not an active Membership of the Organization, and
	// ErrTooManyParticipants when the meeting holds MaxParticipants already.
	AddParticipant(
		ctx context.Context, organization organizations.ID, meeting MeetingID, participant Participant, createdAt time.Time,
		change audit.Record,
	) (Participant, error)
	// RemoveParticipant removes the participant from the meeting. When the meeting is no longer
	// Scheduled it also stores change, in the same transaction. It returns ErrParticipantNotListed when
	// the meeting has no such participant, and ErrParticipantRecorded when the participant was marked
	// present at the start of recording.
	RemoveParticipant(
		ctx context.Context, organization organizations.ID, meeting MeetingID, participant ParticipantID, change audit.Record,
	) error
	// ListParticipants returns the participants of the meeting in the order they were added.
	ListParticipants(ctx context.Context, organization organizations.ID, meeting MeetingID) ([]Participant, error)
	// IsParticipant tells whether membership is an internal participant of the meeting.
	IsParticipant(
		ctx context.Context, organization organizations.ID, meeting MeetingID, membership directory.MembershipID,
	) (bool, error)
}

func parseParticipant(input ParticipantInput) (Participant, error) {
	if input.Membership != "" {
		return parseInternalParticipant(input)
	}
	name, role := strings.TrimSpace(input.Name), strings.TrimSpace(input.Role)
	if name == "" || utf8.RuneCountInString(name) > maxParticipantNameLength ||
		utf8.RuneCountInString(role) > maxParticipantRoleLength {
		return Participant{}, ErrInvalidParticipant
	}
	return Participant{Name: name, Role: role}, nil
}

func parseInternalParticipant(input ParticipantInput) (Participant, error) {
	if strings.TrimSpace(input.Name) != "" || strings.TrimSpace(input.Role) != "" {
		return Participant{}, ErrInvalidParticipant
	}
	if !isCanonicalUUID(input.Membership) {
		return Participant{}, ErrParticipantNotFound
	}
	return Participant{Membership: directory.MembershipID(input.Membership)}, nil
}

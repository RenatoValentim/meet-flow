package meetings

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	maxParticipantNameLength = 200
	maxParticipantRoleLength = 200

	// MaxParticipants is the number of participants one meeting holds.
	MaxParticipants = 100
)

// Participant is a person invited to a meeting. An internal participant has a Membership and no Name.
// An external participant has a Name and an optional Role, and never has a login or access.
type Participant struct {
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
	// AddParticipant adds participant to the meeting at createdAt. Adding an internal participant that
	// is already there changes nothing. It returns ErrMeetingNotFound when the Organization has no such
	// meeting, ErrParticipantNotFound when an internal participant is not an active Membership of the
	// Organization, and ErrTooManyParticipants when the meeting holds MaxParticipants already.
	AddParticipant(
		ctx context.Context, organization organizations.ID, meeting MeetingID, participant Participant, createdAt time.Time,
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
	parsed, err := uuid.Parse(input.Membership)
	if err != nil || parsed.String() != input.Membership {
		return Participant{}, ErrParticipantNotFound
	}
	return Participant{Membership: directory.MembershipID(input.Membership)}, nil
}

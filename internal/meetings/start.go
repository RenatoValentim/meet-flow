package meetings

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// StartInput is what the Meeting Organizer supplies to start recording. Notice is the identifier of
// the Recording Notice the Organizer confirmed was given; Present lists the identifiers of the
// participants who are present.
type StartInput struct {
	Notice  string
	Present []string
}

// NewRecording is a start of recording ready to be stored. Notice is the confirmed Recording Notice.
type NewRecording struct {
	ID           string
	Organization organizations.ID
	Meeting      MeetingID
	Membership   directory.MembershipID
	Notice       string
	Present      []string
	ConfirmedAt  time.Time
}

// Confirmation is the stored proof that a Recording Notice was confirmed before recording started:
// who confirmed, when, which version of which notice, and who was present.
type Confirmation struct {
	Meeting       MeetingID
	Membership    directory.MembershipID
	NoticeSource  NoticeSource
	NoticeID      string
	NoticeVersion int
	ConfirmedAt   time.Time
	Present       []string
}

// Start confirms the Recording Notice input.Notice and starts recording the meeting of Organization
// id, in one step. It returns ErrMeetingNotFound for a meeting member may not read, ErrStartDenied
// unless member is the Meeting Organizer and still a Department Manager or Collaborator of its
// Department, ErrMeetingNotScheduled when recording already started, ErrNoticeNotConfirmed without a
// notice, ErrPresentUnknown, ErrNoticeNotFound when no notice is in effect, or ErrNoticeSuperseded
// when a newer notice has been published than the one confirmed.
func (s *Service) Start(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, input StartInput,
) (Confirmation, error) {
	actor, found, err := s.readableMeeting(ctx, member, id, rawMeeting)
	if err != nil {
		return Confirmation{}, err
	}
	if !Allows(actor, AccessRequest{Action: ActionStart, Department: found.Department, Organizer: found.Organizer}) {
		return Confirmation{}, ErrStartDenied
	}
	if found.Status != StatusScheduled {
		return Confirmation{}, ErrMeetingNotScheduled
	}
	notice, present, err := parseStart(input)
	if err != nil {
		return Confirmation{}, err
	}
	recordID, err := s.newID()
	if err != nil {
		return Confirmation{}, err
	}
	confirmed, err := s.Recording.StartRecording(ctx, NewRecording{
		ID: string(recordID), Organization: id, Meeting: found.ID, Membership: actor.Membership, Notice: notice,
		Present: present, ConfirmedAt: s.Clock.Now(),
	})
	if err != nil {
		return Confirmation{}, fmt.Errorf("start recording: %w", err)
	}
	return confirmed, nil
}

func parseStart(input StartInput) (string, []string, error) {
	if !isIdentifier(input.Notice) {
		return "", nil, ErrNoticeNotConfirmed
	}
	if len(input.Present) > MaxParticipants {
		return "", nil, ErrPresentUnknown
	}
	seen := make(map[string]bool, len(input.Present))
	present := make([]string, 0, len(input.Present))
	for _, raw := range input.Present {
		if !isIdentifier(raw) {
			return "", nil, ErrPresentUnknown
		}
		if !seen[raw] {
			seen[raw] = true
			present = append(present, raw)
		}
	}
	return input.Notice, present, nil
}

func isIdentifier(raw string) bool {
	parsed, err := uuid.Parse(raw)
	return err == nil && parsed.String() == raw
}

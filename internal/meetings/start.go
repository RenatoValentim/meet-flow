package meetings

import (
	"context"
	"fmt"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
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

// NewRecording is a start of recording ready to be stored. Notice is the confirmed Recording Notice and
// Record is the Audit Record of the start, which holds identifiers only.
type NewRecording struct {
	ID           string
	Organization organizations.ID
	Meeting      MeetingID
	Membership   directory.MembershipID
	Notice       NoticeID
	Present      []ParticipantID
	ConfirmedAt  time.Time
	Record       audit.Record

	DeviceSecretHash DeviceSecretHash
}

// Confirmation is the stored proof that a Recording Notice was confirmed before recording started:
// who confirmed, when, which version of which notice, and who was present. DeviceSecret is the secret of
// the recording device that started the recording, shown once, when recording starts.
type Confirmation struct {
	Meeting       MeetingID
	Membership    directory.MembershipID
	NoticeSource  NoticeSource
	NoticeID      NoticeID
	NoticeVersion int
	ConfirmedAt   time.Time
	Present       []ParticipantID
	DeviceSecret  string
}

// Start confirms the Recording Notice input.Notice and starts recording the meeting of Organization
// id, in one step. It returns ErrMeetingNotFound for a meeting member may not read, ErrStartDenied
// unless member is the Meeting Organizer and still a Department Manager or Collaborator of its
// Department, ErrMeetingNotScheduled when recording already started, ErrNoticeNotConfirmed without a
// notice, ErrTooManyPresent, ErrPresentUnknown, ErrNoticeNotFound when no notice is in effect, or ErrNoticeSuperseded
// when a newer notice has been published than the one confirmed. The Confirmation carries the secret
// of the recording device, which the platform keeps only as a hash and never shows again.
func (s *Service) Start(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, input StartInput,
) (Confirmation, error) {
	actor, found, err := s.readableMeeting(ctx, member, id, rawMeeting)
	if err != nil {
		return Confirmation{}, err
	}
	if err := authorize(actor, found, ActionStart); err != nil {
		return Confirmation{}, err
	}
	if found.Status != StatusScheduled {
		return Confirmation{}, ErrMeetingNotScheduled
	}
	notice, present, err := parseStart(input)
	if err != nil {
		return Confirmation{}, err
	}
	confirmationID, err := s.newID()
	if err != nil {
		return Confirmation{}, err
	}
	record, err := s.meetingRecord(member, found, audit.ActionRecordingStarted)
	if err != nil {
		return Confirmation{}, err
	}
	secret, err := newDeviceSecret(s.Randomness)
	if err != nil {
		return Confirmation{}, err
	}
	confirmed, err := s.Recording.StartRecording(ctx, NewRecording{
		ID: string(confirmationID), Organization: id, Meeting: found.ID, Membership: actor.Membership, Notice: notice,
		Present: present, ConfirmedAt: s.Clock.Now(), Record: record, DeviceSecretHash: HashDeviceSecret(secret),
	})
	if err != nil {
		return Confirmation{}, fmt.Errorf("start recording: %w", err)
	}
	confirmed.DeviceSecret = secret
	return confirmed, nil
}

func parseStart(input StartInput) (NoticeID, []ParticipantID, error) {
	if !isCanonicalUUID(input.Notice) {
		return "", nil, ErrNoticeNotConfirmed
	}
	if len(input.Present) > MaxParticipants {
		return "", nil, ErrTooManyPresent
	}
	seen := make(map[ParticipantID]bool, len(input.Present))
	present := make([]ParticipantID, 0, len(input.Present))
	for _, raw := range input.Present {
		if !isCanonicalUUID(raw) {
			return "", nil, ErrPresentUnknown
		}
		participant := ParticipantID(raw)
		if !seen[participant] {
			seen[participant] = true
			present = append(present, participant)
		}
	}
	return NoticeID(input.Notice), present, nil
}

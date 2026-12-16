package meetings

import (
	"context"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// NewTakeover is a takeover of a recording ready to be stored. DeviceSecretHash is the hash of the
// secret of the new recording device, and Record is the Audit Record of the takeover, which holds
// identifiers only.
type NewTakeover struct {
	Organization     organizations.ID
	Meeting          MeetingID
	DeviceSecretHash DeviceSecretHash
	Record           audit.Record
}

// TakenOver is the continuation of a recording on a new device. DeviceSecret is the secret of the new
// recording device, shown once; the previous device is refused from now on.
type TakenOver struct {
	Meeting      MeetingID
	DeviceSecret string
}

// TakeOverRecording continues the recording of the Recording or Paused meeting of Organization id on
// another device: it replaces the recording device secret and stores an Audit Record, in one step. It
// returns ErrMeetingNotFound for a meeting member may not read, ErrTakeOverDenied unless member is the
// Meeting Organizer and still a Department Manager or Collaborator of its Department, or a StateRefusal
// of ErrMeetingNotAcceptingAudio naming the current state. The result carries the new secret, which the
// platform keeps only as a hash and never shows again.
func (s *Service) TakeOverRecording(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string,
) (TakenOver, error) {
	actor, found, err := s.readableMeeting(ctx, member, id, rawMeeting)
	if err != nil {
		return TakenOver{}, err
	}
	if err := authorize(actor, found, ActionTakeOver); err != nil {
		return TakenOver{}, err
	}
	if found.Status != StatusRecording && found.Status != StatusPaused {
		return TakenOver{}, StateRefusal{Refusal: ErrMeetingNotAcceptingAudio, Current: found.Status}
	}
	record, err := s.meetingRecord(member, found, audit.ActionRecordingTakenOver)
	if err != nil {
		return TakenOver{}, err
	}
	secret, err := newDeviceSecret(s.Randomness)
	if err != nil {
		return TakenOver{}, err
	}
	if err := s.Recording.TakeOverRecording(ctx, NewTakeover{
		Organization: id, Meeting: found.ID, DeviceSecretHash: HashDeviceSecret(secret), Record: record,
	}); err != nil {
		return TakenOver{}, fmt.Errorf("take over recording: %w", err)
	}
	return TakenOver{Meeting: found.ID, DeviceSecret: secret}, nil
}

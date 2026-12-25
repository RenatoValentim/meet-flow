package transcripts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// MaxVoiceNameLength is how many characters the name of a voice may have (decision D19).
const MaxVoiceNameLength = 200

// ErrInvalidVoiceName means the name is empty or longer than MaxVoiceNameLength characters.
var ErrInvalidVoiceName = errors.New("invalid voice name")

// SealedVoiceName is the encrypted name a person gave to a voice.
type SealedVoiceName struct {
	Voice      Voice
	SealedName []byte
}

// VoiceNameChange is a voice named, or left without a name when SealedName is nil. Record is its Audit
// Record, which never holds the name.
type VoiceNameChange struct {
	Waiting
	SealedVoiceName
	Record audit.Record
}

// VoiceNameStore keeps who the voices of Transcripts are.
type VoiceNameStore interface {
	// ChangeVoiceName replaces the name of the voice, or removes it when change.SealedName is nil, and stores
	// change.Record, in one transaction. It changes nothing when the Transcript is not ready.
	ChangeVoiceName(ctx context.Context, change VoiceNameChange) error
}

func voiceOwner(organization organizations.ID, meeting meetings.MeetingID, voice Voice) []byte {
	return fmt.Appendf(nil, "%s/%s/voice/%d", organization, meeting, voice)
}

func parseVoiceName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > MaxVoiceNameLength {
		return "", ErrInvalidVoiceName
	}
	return name, nil
}

// NameVoice says who the voice shown as label is, in every turn of that voice, and returns the Transcript as it
// is then. A voice that already has a name gets the new one. It returns meetings.ErrMeetingNotFound for a
// meeting member may not read, meetings.ErrEditDenied for one member may read but not edit,
// ErrInvalidVoiceName, or ErrVoiceNotFound.
func (s *Service) NameVoice(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting, label, rawName string,
) (Transcript, error) {
	name, err := parseVoiceName(rawName)
	if err != nil {
		return Transcript{}, err
	}
	return s.changeVoiceName(ctx, member, id, rawMeeting, label, name)
}

// UnnameVoice takes back who the voice shown as label is, and returns the Transcript as it is then. A voice
// without a name is left as it is. It returns the errors of NameVoice, except ErrInvalidVoiceName.
func (s *Service) UnnameVoice(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting, label string,
) (Transcript, error) {
	return s.changeVoiceName(ctx, member, id, rawMeeting, label, "")
}

func (s *Service) changeVoiceName(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting, label, name string,
) (Transcript, error) {
	meeting, stored, err := s.editable(ctx, member, id, rawMeeting)
	if err != nil {
		return Transcript{}, err
	}
	of := Waiting{Organization: id, Meeting: meeting.ID}
	voices, err := s.openVoices(of, stored)
	if err != nil {
		return Transcript{}, err
	}
	voice, err := findVoice(voices, label)
	if err != nil {
		return Transcript{}, err
	}
	if voice.Name != name {
		if err := s.storeVoiceName(ctx, member, of, IdentifiedVoice{Voice: voice.Voice, Name: name}); err != nil {
			return Transcript{}, err
		}
	}
	return s.Read(ctx, member, id, rawMeeting)
}

func (s *Service) storeVoiceName(ctx context.Context, member organizations.Member, of Waiting, named IdentifiedVoice) error {
	change := VoiceNameChange{Waiting: of, SealedVoiceName: SealedVoiceName{Voice: named.Voice}}
	action := audit.ActionVoiceUnnamed
	var err error
	if named.Name != "" {
		action = audit.ActionVoiceNamed
		if change.SealedName, err = s.Sealer.Seal([]byte(named.Name), voiceOwner(of.Organization, of.Meeting, named.Voice)); err != nil {
			return fmt.Errorf("seal voice name: %w", err)
		}
	}
	if change.Record, err = s.recordOf(member, of, action); err != nil {
		return err
	}
	if err := s.VoiceNames.ChangeVoiceName(ctx, change); err != nil {
		return fmt.Errorf("change voice name: %w", err)
	}
	return nil
}

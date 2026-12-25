package transcripts

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

var (
	// ErrTurnNotFound means the Transcript has no such turn.
	ErrTurnNotFound = errors.New("turn not found")
	// ErrTurnChanged means the turn was corrected after the version the person was looking at.
	ErrTurnChanged = errors.New("turn changed")
)

// SeenTurn is a turn a person corrects and the version of it on their screen.
type SeenTurn struct {
	Number  int
	Version int
}

// Revision is a turn as a correction leaves it: its Version is the one after the version it corrects, and 1 for
// a turn that a split adds. Removed marks a turn that was joined to another.
type Revision struct {
	SealedTurn
	Removed bool
}

// Correction is the turns one change leaves different. Record tells who made it and when, and never holds text.
type Correction struct {
	Waiting
	Turns  []Revision
	Record audit.Record
}

// CorrectionStore keeps every correction of the turns of Transcripts, apart from what the service returned.
type CorrectionStore interface {
	// CorrectTurns stores correction and its Audit Record in one transaction. It returns ErrTurnChanged and
	// stores nothing when the version of any of its turns does not follow the current one, or the Transcript is
	// not ready.
	CorrectTurns(ctx context.Context, correction Correction) error
}

type revisedTurn struct {
	Turn
	removed bool
}

type openTranscript struct {
	turns     []Turn
	voices    []IdentifiedVoice
	gaps      []meetings.Span
	lastTurn  int
	lastVoice Voice
}

func (o openTranscript) position(number int) (int, error) {
	at := slices.IndexFunc(o.turns, func(turn Turn) bool { return turn.Number == number })
	if at < 0 {
		return 0, ErrTurnNotFound
	}
	return at, nil
}

func (o openTranscript) find(seen SeenTurn) (Turn, error) {
	at, err := o.position(seen.Number)
	if err != nil {
		return Turn{}, err
	}
	if o.turns[at].Version != seen.Version {
		return Turn{}, ErrTurnChanged
	}
	return o.turns[at], nil
}

func correctionOwner(organization organizations.ID, meeting meetings.MeetingID, turn, version int) []byte {
	return fmt.Appendf(nil, "%s/%s/turn/%d/version/%d", organization, meeting, turn, version)
}

// revise stores what change makes of the current Transcript, unless it makes nothing, and returns the Transcript
// as it is then.
func (s *Service) revise(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, change func(openTranscript) ([]revisedTurn, error),
) (Transcript, error) {
	meeting, stored, err := s.editable(ctx, member, id, rawMeeting)
	if err != nil {
		return Transcript{}, err
	}
	of := Waiting{Organization: id, Meeting: meeting.ID}
	current, err := s.open(of, meeting, stored)
	if err != nil {
		return Transcript{}, err
	}
	revised, err := change(current)
	if err != nil {
		return Transcript{}, err
	}
	if len(revised) > 0 {
		if err := s.storeCorrection(ctx, member, of, revised); err != nil {
			return Transcript{}, err
		}
	}
	return s.Read(ctx, member, id, rawMeeting)
}

func (s *Service) open(of Waiting, meeting meetings.Meeting, stored StoredTranscript) (openTranscript, error) {
	turns, err := s.openTurns(of, stored.Turns)
	if err != nil {
		return openTranscript{}, err
	}
	voices, err := s.openVoices(of, stored)
	if err != nil {
		return openTranscript{}, err
	}
	return openTranscript{turns: turns, voices: voices, gaps: gapsOf(meeting), lastTurn: stored.LastTurn, lastVoice: stored.LastVoice}, nil
}

func (s *Service) storeCorrection(ctx context.Context, member organizations.Member, of Waiting, revised []revisedTurn) error {
	correction := Correction{Waiting: of, Turns: make([]Revision, 0, len(revised))}
	for _, turn := range revised {
		turn.Version++
		sealed, err := s.Sealer.Seal([]byte(turn.Text), correctionOwner(of.Organization, of.Meeting, turn.Number, turn.Version))
		if err != nil {
			return fmt.Errorf("seal turn %d: %w", turn.Number, err)
		}
		turn.Text = ""
		correction.Turns = append(correction.Turns, Revision{SealedTurn: SealedTurn{Turn: turn.Turn, SealedText: sealed}, Removed: turn.removed})
	}
	var err error
	if correction.Record, err = s.recordOf(member, of, audit.ActionTranscriptCorrected); err != nil {
		return err
	}
	if err := s.Corrections.CorrectTurns(ctx, correction); err != nil {
		return fmt.Errorf("correct turns: %w", err)
	}
	return nil
}

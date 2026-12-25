package transcripts

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// MaxTurnTextLength is how many characters the text of a corrected turn may have (decision D19).
const MaxTurnTextLength = 10_000

var (
	// ErrTurnNotFound means the Transcript has no such turn.
	ErrTurnNotFound = errors.New("turn not found")
	// ErrTurnChanged means the turn was corrected after the version the person was looking at.
	ErrTurnChanged = errors.New("turn changed")
	// ErrInvalidTurnText means the text is empty or longer than MaxTurnTextLength characters.
	ErrInvalidTurnText = errors.New("invalid turn text")
)

// SeenTurn is the turn a person corrects, as its number was shown, and the version of it on their screen.
type SeenTurn struct {
	Number  string
	Version int
}

// TurnCorrection is new text for a turn, stored as Version, the one after the version it corrects.
// Record tells who corrected it and when, and never holds the text.
type TurnCorrection struct {
	Waiting
	Turn       int
	Version    int
	SealedText []byte
	Record     audit.Record
}

// CorrectionStore keeps every correction of the turns of Transcripts, apart from what the service returned.
type CorrectionStore interface {
	// CorrectTurn stores correction and its Audit Record in one transaction. It returns ErrTurnChanged and
	// stores nothing when correction.Version does not follow the current version of the turn, or the
	// Transcript is not ready.
	CorrectTurn(ctx context.Context, correction TurnCorrection) error
}

func correctionOwner(organization organizations.ID, meeting meetings.MeetingID, turn, version int) []byte {
	return fmt.Appendf(nil, "%s/%s/turn/%d/version/%d", organization, meeting, turn, version)
}

func parseTurnText(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if text == "" || utf8.RuneCountInString(text) > MaxTurnTextLength {
		return "", ErrInvalidTurnText
	}
	return text, nil
}

func findTurn(turns []Turn, number string) (Turn, error) {
	wanted, err := strconv.Atoi(number)
	if err != nil {
		return Turn{}, ErrTurnNotFound
	}
	at := slices.IndexFunc(turns, func(turn Turn) bool { return turn.Number == wanted })
	if at < 0 {
		return Turn{}, ErrTurnNotFound
	}
	return turns[at], nil
}

// CorrectTurn replaces the text everyone reads in the turn seen, and returns the Transcript as it is then. What the
// service returned and every earlier correction are kept. Text equal to the current one stores nothing. It
// returns meetings.ErrMeetingNotFound for a meeting member may not read, meetings.ErrEditDenied for one
// member may read but not edit, ErrInvalidTurnText, ErrTurnNotFound, or ErrTurnChanged when somebody
// corrected the turn after seen.Version.
func (s *Service) CorrectTurn(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, seen SeenTurn, rawText string,
) (Transcript, error) {
	text, err := parseTurnText(rawText)
	if err != nil {
		return Transcript{}, err
	}
	meeting, stored, err := s.editable(ctx, member, id, rawMeeting)
	if err != nil {
		return Transcript{}, err
	}
	of := Waiting{Organization: id, Meeting: meeting.ID}
	turns, err := s.openTurns(of, stored.Turns)
	if err != nil {
		return Transcript{}, err
	}
	turn, err := findTurn(turns, seen.Number)
	if err != nil {
		return Transcript{}, err
	}
	if turn.Text != text {
		if err := s.storeCorrection(ctx, member, TurnCorrection{Waiting: of, Turn: turn.Number, Version: seen.Version + 1}, text); err != nil {
			return Transcript{}, err
		}
	}
	return s.Read(ctx, member, id, rawMeeting)
}

func (s *Service) storeCorrection(ctx context.Context, member organizations.Member, correction TurnCorrection, text string) error {
	var err error
	owner := correctionOwner(correction.Organization, correction.Meeting, correction.Turn, correction.Version)
	if correction.SealedText, err = s.Sealer.Seal([]byte(text), owner); err != nil {
		return fmt.Errorf("seal correction: %w", err)
	}
	if correction.Record, err = s.recordOf(member, correction.Waiting, audit.ActionTranscriptCorrected); err != nil {
		return err
	}
	if err := s.Corrections.CorrectTurn(ctx, correction); err != nil {
		return fmt.Errorf("correct turn: %w", err)
	}
	return nil
}

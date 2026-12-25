package transcripts

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

// MaxTurnTextLength is how many characters the text of a corrected turn may have (decision D19).
const MaxTurnTextLength = 10_000

// ErrInvalidTurnText means the text is empty or longer than MaxTurnTextLength characters.
var ErrInvalidTurnText = errors.New("invalid turn text")

func parseTurnText(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if text == "" || utf8.RuneCountInString(text) > MaxTurnTextLength {
		return "", ErrInvalidTurnText
	}
	return text, nil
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
	return s.revise(ctx, member, id, rawMeeting, func(current openTranscript) ([]revisedTurn, error) {
		at, err := current.position(seen.Number)
		if err != nil || current.turns[at].Text == text {
			return nil, err
		}
		if _, err := current.find(seen); err != nil {
			return nil, err
		}
		turn := current.turns[at]
		turn.Text, turn.Unintelligible = text, false
		return []revisedTurn{{Turn: turn}}, nil
	})
}

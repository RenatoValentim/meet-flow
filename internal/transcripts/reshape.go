package transcripts

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const shortestPart = time.Millisecond

var (
	// ErrInvalidSplit means the place to split a turn leaves one of the parts without text, or without time.
	ErrInvalidSplit = errors.New("invalid split")
	// ErrTurnsApart means two turns do not follow one another in the same segment of the recording, with no
	// other turn and no missing audio between them.
	ErrTurnsApart = errors.New("turns apart")
	// ErrJoinedTextTooLong means two turns together have more than MaxTurnTextLength characters.
	ErrJoinedTextTooLong = errors.New("joined text too long")
)

// GiveTurn says the turn seen was spoken by the voice shown as label, or by a new voice when label is empty, and
// returns the Transcript as it is then. It returns the errors of CorrectTurn, except ErrInvalidTurnText, or
// ErrVoiceNotFound.
func (s *Service) GiveTurn(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, seen SeenTurn, label string,
) (Transcript, error) {
	return s.revise(ctx, member, id, rawMeeting, func(current openTranscript) ([]revisedTurn, error) {
		turn, err := current.find(seen)
		if err != nil {
			return nil, err
		}
		speaker := IdentifiedVoice{Voice: current.lastVoice + 1}
		if label != "" {
			if speaker, err = findVoice(current.voices, label); err != nil {
				return nil, err
			}
		}
		if turn.Voice == speaker.Voice {
			return nil, nil
		}
		turn.Voice = speaker.Voice
		return []revisedTurn{{Turn: turn}}, nil
	})
}

// SplitTurn splits the turn seen in two after the first at characters of its text, and returns the Transcript as it
// is then. Both parts keep the voice. The moment between them is estimated from how much text comes before,
// and is always inside the turn. It returns the errors of CorrectTurn, except ErrInvalidTurnText, or
// ErrInvalidSplit.
func (s *Service) SplitTurn(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, seen SeenTurn, at int,
) (Transcript, error) {
	return s.revise(ctx, member, id, rawMeeting, func(current openTranscript) ([]revisedTurn, error) {
		turn, err := current.find(seen)
		if err != nil {
			return nil, err
		}
		first, second, err := split(turn, at)
		if err != nil {
			return nil, err
		}
		second.Number, second.Version = current.lastTurn+1, 0
		return []revisedTurn{{Turn: first}, {Turn: second}}, nil
	})
}

// JoinTurns puts the turn next at the end of the turn seen, which keeps its voice, and returns the Transcript as it
// is then. It returns the errors of CorrectTurn, except ErrInvalidTurnText, or ErrTurnsApart or
// ErrJoinedTextTooLong.
func (s *Service) JoinTurns(
	ctx context.Context, member organizations.Member, id organizations.ID, rawMeeting string, seen, next SeenTurn,
) (Transcript, error) {
	return s.revise(ctx, member, id, rawMeeting, func(current openTranscript) ([]revisedTurn, error) {
		first, err := current.find(seen)
		if err != nil {
			return nil, err
		}
		second, err := current.find(next)
		if err != nil {
			return nil, err
		}
		if !current.together(first, second) {
			return nil, ErrTurnsApart
		}
		joined := join(first, second)
		if utf8.RuneCountInString(joined.Text) > MaxTurnTextLength {
			return nil, ErrJoinedTextTooLong
		}
		return []revisedTurn{{Turn: joined}, {Turn: second, removed: true}}, nil
	})
}

func (o openTranscript) together(first, second Turn) bool {
	at := slices.IndexFunc(o.turns, func(turn Turn) bool { return turn.Number == first.Number })
	if at+1 >= len(o.turns) || o.turns[at+1].Number != second.Number || first.Audio.Segment != second.Audio.Segment {
		return false
	}
	return !slices.ContainsFunc(o.gaps, func(gap meetings.Span) bool { return gap.Start > first.Start && gap.Start <= second.Start })
}

func split(turn Turn, at int) (first, second Turn, err error) {
	text, spoken := []rune(turn.Text), turn.End-turn.Start
	if at <= 0 || at >= len(text) || spoken < 2*shortestPart {
		return Turn{}, Turn{}, ErrInvalidSplit
	}
	first, second = turn, turn
	first.Text, second.Text = strings.TrimSpace(string(text[:at])), strings.TrimSpace(string(text[at:]))
	if first.Text == "" || second.Text == "" {
		return Turn{}, Turn{}, ErrInvalidSplit
	}
	before := (spoken * time.Duration(at) / time.Duration(len(text))).Truncate(time.Millisecond)
	before = min(max(before, shortestPart), spoken-shortestPart)
	first.End = turn.Start + before
	second.Start = first.End
	second.Audio.Offset += before
	return first, second, nil
}

func join(first, second Turn) Turn {
	joined := first
	joined.End = max(first.End, second.End)
	joined.Text = strings.TrimSpace(first.Text + " " + second.Text)
	joined.Overlapping = first.Overlapping || second.Overlapping
	joined.Unintelligible = first.Unintelligible || second.Unintelligible
	return joined
}

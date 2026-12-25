package transcripts_test

import (
	"errors"
	"testing"
	"testing/quick"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

type reshaping struct {
	Join  bool
	Turn  uint8
	Place uint8
}

func (r reshaping) apply(s correctingSetting, turns []transcripts.Turn) (transcripts.Transcript, error) {
	at := int(r.Turn) % len(turns)
	picked := seen(turns[at].Number, turns[at].Version)
	if !r.Join {
		return s.split(picked, int(r.Place)%(len([]rune(turns[at].Text))+1))
	}
	next := turns[min(at+1, len(turns)-1)]
	return s.join(picked, seen(next.Number, next.Version))
}

func short(length uint8) time.Duration { return time.Duration(length%8) * time.Millisecond }

func TestComponentSplittingAndJoiningInAnyOrderLoseNoTextAndKeepTurnsInOrder(t *testing.T) {
	property := func(changes []reshaping, lengths [3]uint8) bool {
		first, second, third := short(lengths[0]), short(lengths[1]), short(lengths[2])
		s := newReshapingSetting(true, working(), nil,
			spoken('1', 1, 0, first, "bom dia a todos e obrigado"), spoken('2', 1, first, first+second, "não é"), spoken('3', 1, first+second, first+second+third, "vamos começar já"))
		read, err := s.service.Read(t.Context(), editor(), organization, "meeting")
		original := letters(turnsOf(read))
		for _, change := range changes {
			after, err := change.apply(s, turnsOf(read))
			if errors.Is(err, transcripts.ErrInvalidSplit) || errors.Is(err, transcripts.ErrTurnsApart) {
				continue
			}
			if err != nil || !inOrder(turnsOf(after)) {
				return false
			}
			read = after
		}
		return err == nil && letters(turnsOf(read)) == original
	}
	if err := quick.Check(property, &quick.Config{MaxCount: 500}); err != nil {
		t.Error(err)
	}
}

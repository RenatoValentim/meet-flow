package transcripts_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

func spoken(number byte, segment int, start, end time.Duration, text string) transcripts.SealedTurn {
	turn := sealed(number, start, end, text)
	turn.Audio = at(segment, start)
	return turn
}

func editor() organizations.Member { return organizations.Member{User: "editor"} }

func seen(number, version int) transcripts.SeenTurn {
	return transcripts.SeenTurn{Number: number, Version: version}
}

func (s correctingSetting) give(turn transcripts.SeenTurn, voice string) (transcripts.Transcript, error) {
	return s.service.GiveTurn(context.Background(), editor(), organization, "meeting", turn, voice)
}

func (s correctingSetting) split(turn transcripts.SeenTurn, place int) (transcripts.Transcript, error) {
	return s.service.SplitTurn(context.Background(), editor(), organization, "meeting", turn, place)
}

func (s correctingSetting) join(first, second transcripts.SeenTurn) (transcripts.Transcript, error) {
	return s.service.JoinTurns(context.Background(), editor(), organization, "meeting", first, second)
}

func turnsOf(read transcripts.Transcript) []transcripts.Turn {
	turns := make([]transcripts.Turn, 0, len(read.Entries))
	for _, entry := range read.Entries {
		if entry.Turn != nil {
			turns = append(turns, *entry.Turn)
		}
	}
	return turns
}

func TestComponentATurnIsGivenToAnExistingVoiceOrToANewOneThatNeverReusesAVoiceThatIsGone(t *testing.T) {
	s := newReshapingSetting(true, working(), nil, spoken('1', 1, 0, 1, "a"), spoken('2', 1, 1, 2, "b"))

	created, err := s.give(seen(2, 0), "")
	back, backErr := s.give(seen(2, 1), "A")
	again, againErr := s.give(seen(2, 2), "")
	same, sameErr := s.give(seen(2, 3), "C")

	if err := errors.Join(err, backErr, againErr, sameErr); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		read transcripts.Transcript
		want transcripts.Voice
	}{"new": {created, 2}, "existing": {back, 1}, "new again": {again, 3}, "unchanged": {same, 3}} {
		if got := turnsOf(c.read)[1]; got.Voice != c.want || got.Text != "b" {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if len(back.Voices) != 1 || len(s.corrections.stored) != 3 {
		t.Errorf("voices %+v, %d changes stored", back.Voices, len(s.corrections.stored))
	}
}

func TestComponentASplitTurnGivesEachPartItsTextVoiceAndAMomentInsideIt(t *testing.T) {
	s := newReshapingSetting(true, working(), nil, spoken('1', 2, 10*time.Second, 20*time.Second, "ação sim"), spoken('2', 2, 20*time.Second, 21*time.Second, "fim"))

	read, err := s.split(seen(1, 0), 4)

	turns := turnsOf(read)
	if err != nil || len(turns) != 3 {
		t.Fatalf("read %+v (%v)", turns, err)
	}
	first, second := turns[0], turns[1]
	if first.Text != "ação" || first.Number != 1 || first.Version != 1 || first.Start != 10*time.Second || first.End != 15*time.Second || first.Audio != at(2, 10*time.Second) {
		t.Errorf("first part %+v", first)
	}
	if second.Text != "sim" || second.Number != 3 || second.Version != 1 || second.Start != 15*time.Second || second.End != 20*time.Second ||
		second.Audio != at(2, 15*time.Second) || second.Voice != 1 {
		t.Errorf("second part %+v", second)
	}
}

func TestComponentAJoinedTurnKeepsTheVoiceOfTheFirstAndTheMarksOfBoth(t *testing.T) {
	second := spoken('2', 1, 5*time.Second, 7*time.Second, "dois")
	second.Voice, second.Overlapping = 2, true
	s := newReshapingSetting(true, working(), []meetings.Span{{Start: 0, End: 0}, {Start: 6 * time.Second, End: 7 * time.Second}}, spoken('1', 1, 0, 9*time.Second, "um"), second)

	read, err := s.join(seen(1, 0), seen(2, 0))

	turns := turnsOf(read)
	if err != nil || len(turns) != 1 || turns[0].Text != "um dois" || turns[0].Voice != 1 || turns[0].End != 9*time.Second || !turns[0].Overlapping || turns[0].Unintelligible {
		t.Errorf("read %+v (%v)", turns, err)
	}
}

func TestComponentAJoinedTurnIsUnintelligibleWhenEitherWas(t *testing.T) {
	for _, marked := range []int{0, 1} {
		turns := []transcripts.SealedTurn{spoken('1', 1, 0, 1, "um"), spoken('2', 1, 1, 2, "dois")}
		turns[marked].Unintelligible = true
		s := newReshapingSetting(true, working(), nil, turns...)

		read, err := s.join(seen(1, 0), seen(2, 0))

		if joined := turnsOf(read); err != nil || len(joined) != 1 || !joined[0].Unintelligible {
			t.Errorf("turn %d marked: %+v (%v)", marked+1, joined, err)
		}
	}
}

func TestComponentTurnsAreApartWhenAudioIsMissingRightWhereTheSecondStarts(t *testing.T) {
	missing := []meetings.Span{{Start: time.Second, End: 2 * time.Second}}
	s := newReshapingSetting(true, working(), missing, spoken('1', 1, 0, time.Second, "um"), spoken('2', 1, time.Second, 3*time.Second, "dois"))

	if _, err := s.join(seen(1, 0), seen(2, 0)); !errors.Is(err, transcripts.ErrTurnsApart) {
		t.Errorf("join: %v", err)
	}
}

func TestComponentAChangeThatMakesNoSenseIsRefusedAndStoresNothing(t *testing.T) {
	half := strings.Repeat("a", transcripts.MaxTurnTextLength/2)
	s := newReshapingSetting(true, working(), []meetings.Span{{Start: 2 * time.Second, End: 3 * time.Second}},
		spoken('1', 1, 0, time.Second, "um dois"), spoken('2', 1, time.Second, 2*time.Second, "x"), spoken('3', 1, 3*time.Second, 4*time.Second, half),
		spoken('4', 1, 4*time.Second, 5*time.Second, half), spoken('5', 2, 5*time.Second, 6*time.Second, "fim"))
	attempt := func(_ transcripts.Transcript, err error) error { return err }
	for name, c := range map[string]struct{ got, want error }{
		"unknown voice": {attempt(s.give(seen(1, 0), "Z")), transcripts.ErrVoiceNotFound}, "outdated voice": {attempt(s.give(seen(1, 1), "")), transcripts.ErrTurnChanged},
		"split at the start": {attempt(s.split(seen(1, 0), 0)), transcripts.ErrInvalidSplit}, "split at the end": {attempt(s.split(seen(1, 0), 7)), transcripts.ErrInvalidSplit},
		"split outside": {attempt(s.split(seen(1, 0), -1)), transcripts.ErrInvalidSplit}, "split past the end": {attempt(s.split(seen(1, 0), 8)), transcripts.ErrInvalidSplit}, "outdated split": {attempt(s.split(seen(1, 1), 3)), transcripts.ErrTurnChanged},
		"join over missing audio": {attempt(s.join(seen(2, 0), seen(3, 0))), transcripts.ErrTurnsApart}, "join over another turn": {attempt(s.join(seen(1, 0), seen(3, 0))), transcripts.ErrTurnsApart},
		"join of two segments": {attempt(s.join(seen(4, 0), seen(5, 0))), transcripts.ErrTurnsApart}, "join backwards": {attempt(s.join(seen(2, 0), seen(1, 0))), transcripts.ErrTurnsApart},
		"join after the last": {attempt(s.join(seen(5, 0), seen(5, 0))), transcripts.ErrTurnsApart}, "join of too much": {attempt(s.join(seen(3, 0), seen(4, 0))), transcripts.ErrJoinedTextTooLong},
		"outdated next": {attempt(s.join(seen(1, 0), seen(2, 1))), transcripts.ErrTurnChanged}, "unknown next": {attempt(s.join(seen(1, 0), seen(9, 0))), transcripts.ErrTurnNotFound},
		"outdated join": {attempt(s.join(seen(1, 1), seen(2, 0))), transcripts.ErrTurnChanged},
	} {
		if !errors.Is(c.got, c.want) {
			t.Errorf("%s: %v, want %v", name, c.got, c.want)
		}
	}
	if len(s.corrections.stored) != 0 {
		t.Errorf("stored %+v", s.corrections.stored)
	}
	reader := newReshapingSetting(false, working(), nil, spoken('1', 1, 0, 1, "um dois"))
	if err := attempt(reader.split(seen(1, 0), 3)); !errors.Is(err, meetings.ErrEditDenied) {
		t.Errorf("a reader: %v", err)
	}
}

func TestComponentEachPartOfASplitTurnLastsAtLeastAMoment(t *testing.T) {
	text := "a" + strings.Repeat("b", 5000)
	for place, want := range map[int]time.Duration{1: time.Millisecond, 5000: 2 * time.Millisecond} {
		s := newReshapingSetting(true, working(), nil, spoken('1', 1, 0, 3*time.Millisecond, text))
		read, err := s.split(seen(1, 0), place)
		if turns := turnsOf(read); err != nil || turns[0].End != want || turns[1].Start != want {
			t.Errorf("split at %d: %+v (%v)", place, read, err)
		}
	}
	s := newReshapingSetting(true, working(), nil, spoken('1', 1, 0, time.Millisecond, text), spoken('2', 1, 1, 1+2*time.Millisecond, text))
	if _, err := s.split(seen(1, 0), 1); !errors.Is(err, transcripts.ErrInvalidSplit) {
		t.Errorf("a turn too short to split: %v", err)
	}
	if _, err := s.split(seen(2, 0), 1); err != nil {
		t.Errorf("the shortest turn that can be split: %v", err)
	}
}

func TestComponentASplitWithOnlySpacesOnOneSideIsRefused(t *testing.T) {
	s := newReshapingSetting(true, working(), nil, spoken('1', 1, 0, time.Second, "  um "))
	for _, place := range []int{1, 4} {
		if _, err := s.split(seen(1, 0), place); !errors.Is(err, transcripts.ErrInvalidSplit) {
			t.Errorf("split at %d: %v", place, err)
		}
	}
}

func TestComponentTwoTurnsOfExactlyTheLongestTextAreJoined(t *testing.T) {
	s := newReshapingSetting(true, working(), nil, spoken('1', 1, 0, 1, strings.Repeat("ã", transcripts.MaxTurnTextLength-2)), spoken('2', 1, 1, 2, "b"))
	if _, err := s.join(seen(1, 0), seen(2, 0)); err != nil {
		t.Errorf("join: %v", err)
	}
}

func letters(turns []transcripts.Turn) string {
	all := ""
	for _, turn := range turns {
		all += strings.Join(strings.Fields(turn.Text), "")
	}
	return all
}

func inOrder(turns []transcripts.Turn) bool {
	return slices.IsSortedFunc(turns, func(a, b transcripts.Turn) int { return int(a.Start - b.Start) }) &&
		!slices.ContainsFunc(turns, func(turn transcripts.Turn) bool { return turn.End < turn.Start || turn.Text == "" })
}

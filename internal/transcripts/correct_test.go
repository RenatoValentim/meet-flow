package transcripts_test

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

type fakeCorrections struct {
	store  *fakeStore
	stored []transcripts.Correction
	err    error
}

func (f *fakeCorrections) CorrectTurns(_ context.Context, correction transcripts.Correction) error {
	if f.err != nil {
		return f.err
	}
	f.stored = append(f.stored, correction)
	kept := &f.store.stored
	for _, turn := range correction.Turns {
		kept.Turns = slices.DeleteFunc(kept.Turns, func(old transcripts.SealedTurn) bool { return old.Number == turn.Number })
		if !turn.Removed {
			kept.Turns = append(kept.Turns, turn.SealedTurn)
		}
		kept.LastTurn, kept.LastVoice = max(kept.LastTurn, turn.Number), max(kept.LastVoice, turn.Voice)
	}
	slices.SortFunc(kept.Turns, func(a, b transcripts.SealedTurn) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.End, b.End), cmp.Compare(a.Number, b.Number))
	})
	return nil
}

type correctingSetting struct {
	corrections *fakeCorrections
	service     *transcripts.Service
}

func newCorrectingSetting(mayEdit bool, dependencies transcripts.Dependencies) correctingSetting {
	return newReshapingSetting(mayEdit, dependencies, nil, sealed('1', 0, 1, "antes"), sealed('2', 1, 2, "depois"))
}

func newReshapingSetting(mayEdit bool, dependencies transcripts.Dependencies, gaps []meetings.Span, turns ...transcripts.SealedTurn) correctingSetting {
	store := &fakeStore{stored: transcripts.StoredTranscript{Status: transcripts.StatusReady, Turns: turns, LastTurn: len(turns), LastVoice: 1}}
	corrections := &fakeCorrections{store: store}
	dependencies.Clock, dependencies.Store, dependencies.Corrections = fakeClock{}, store, corrections
	dependencies.Meetings = fakeMeetings{mayEdit: mayEdit, meeting: meetings.Meeting{
		ID: "meeting", Organization: organization, Recording: &meetings.RecordingSummary{Gaps: gaps},
	}}
	return correctingSetting{corrections: corrections, service: transcripts.NewService(dependencies)}
}

func working() transcripts.Dependencies {
	return transcripts.Dependencies{Randomness: rand.Reader, Sealer: fakeSealer{}}
}

func (s correctingSetting) correct(turn, version int, text string) (transcripts.Transcript, error) {
	seen := transcripts.SeenTurn{Number: turn, Version: version}
	return s.service.CorrectTurn(context.Background(), organizations.Member{User: "editor"}, organization, "meeting", seen, text)
}

func TestComponentACorrectionIsStoredSealedForItsVersionWithAnAuditRecordAndRead(t *testing.T) {
	s := newCorrectingSetting(true, working())

	first, err := s.correct(2, 0, "  corrigido ")
	second, secondErr := s.correct(2, 1, "de novo")

	if err != nil || secondErr != nil || first.Entries[1].Turn.Text != "corrigido" || second.Entries[1].Turn.Text != "de novo" ||
		second.Entries[1].Turn.Version != 2 || second.Entries[0].Turn.Text != "antes" {
		t.Fatalf("read %+v (%v), then %+v (%v)", first, err, second, secondErr)
	}
	got := s.corrections.stored[1]
	turn := got.Turns[0]
	if len(got.Turns) != 1 || got.Record.ID == "" || turn.Number != 2 || turn.Version != 2 || turn.Text != "" || turn.Removed || got.Meeting != "meeting" || got.Organization != organization ||
		string(turn.SealedText) != "organization/meeting/turn/2/version/2|de novo" {
		t.Errorf("stored %+v", got)
	}
	got.Record.ID = ""
	want := audit.Record{
		Actor: "editor", Action: audit.ActionTranscriptCorrected, OrganizationID: "organization", OccurredAt: fakeClock{}.Now(), MeetingID: "meeting",
	}
	if !reflect.DeepEqual(got.Record, want) {
		t.Errorf("record %+v", got.Record)
	}
}

func TestComponentACorrectionThatChangesNothingIsNotStored(t *testing.T) {
	s := newCorrectingSetting(true, working())
	if read, err := s.correct(1, 0, " antes\n"); err != nil || read.Entries[0].Turn.Version != 0 || len(s.corrections.stored) != 0 {
		t.Errorf("read %+v (%v), stored %+v", read, err, s.corrections.stored)
	}
}

func TestComponentACorrectionIsRefusedWithItsReason(t *testing.T) {
	for name, c := range map[string]struct {
		mayEdit bool
		turn    int
		text    string
		want    error
	}{
		"reader": {false, 1, "texto", meetings.ErrEditDenied}, "blank": {true, 1, " \n ", transcripts.ErrInvalidTurnText},
		"too long":     {true, 1, strings.Repeat("ã", transcripts.MaxTurnTextLength+1), transcripts.ErrInvalidTurnText},
		"unknown turn": {true, 3, "texto", transcripts.ErrTurnNotFound},
	} {
		s := newCorrectingSetting(c.mayEdit, working())
		if _, err := s.correct(c.turn, 0, c.text); !errors.Is(err, c.want) || len(s.corrections.stored) != 0 {
			t.Errorf("%s: %v, stored %+v", name, err, s.corrections.stored)
		}
	}
	outdated := newCorrectingSetting(true, working())
	if _, err := outdated.correct(1, 1, "texto"); !errors.Is(err, transcripts.ErrTurnChanged) || len(outdated.corrections.stored) != 0 {
		t.Errorf("an outdated version: %v", err)
	}
	if _, err := newCorrectingSetting(true, working()).correct(1, 0, strings.Repeat("ã", transcripts.MaxTurnTextLength)); err != nil {
		t.Errorf("the longest text is refused: %v", err)
	}
}

func TestComponentAFailureWhileCorrectingIsReported(t *testing.T) {
	failure := errors.New("broken")
	unsealed, unnumbered := working(), working()
	unsealed.Sealer, unnumbered.Randomness = fakeSealer{err: failure}, strings.NewReader("")
	for name, dependencies := range map[string]transcripts.Dependencies{"sealer": unsealed, "randomness": unnumbered} {
		s := newCorrectingSetting(true, dependencies)
		if _, err := s.correct(1, 0, "texto"); err == nil || len(s.corrections.stored) != 0 {
			t.Errorf("%s: %v", name, err)
		}
	}
	s := newCorrectingSetting(true, working())
	s.corrections.err = transcripts.ErrTurnChanged
	if _, err := s.correct(1, 0, "texto"); !errors.Is(err, transcripts.ErrTurnChanged) {
		t.Errorf("an outdated version is reported as %v", err)
	}
	s.corrections.store.stored.Turns[0].SealedText = []byte("altered")
	if _, err := s.correct(1, 0, "texto"); err == nil || !strings.Contains(err.Error(), "turn 1:") {
		t.Errorf("an altered text is reported as %v", err)
	}
}

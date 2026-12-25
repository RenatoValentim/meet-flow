package transcripts_test

import (
	"context"
	"crypto/rand"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

type fakeCorrections struct {
	store  *fakeStore
	stored []transcripts.TurnCorrection
	err    error
}

func (f *fakeCorrections) CorrectTurn(_ context.Context, correction transcripts.TurnCorrection) error {
	if f.err != nil {
		return f.err
	}
	f.stored = append(f.stored, correction)
	turn := &f.store.stored.Turns[correction.Turn-1]
	turn.Version, turn.SealedText = correction.Version, correction.SealedText
	return nil
}

type correctingSetting struct {
	corrections *fakeCorrections
	service     *transcripts.Service
}

func newCorrectingSetting(mayEdit bool, dependencies transcripts.Dependencies) correctingSetting {
	store := &fakeStore{stored: transcripts.StoredTranscript{
		Status: transcripts.StatusReady, Turns: []transcripts.SealedTurn{sealed('1', 0, 1, "antes"), sealed('2', 1, 2, "depois")},
	}}
	corrections := &fakeCorrections{store: store}
	dependencies.Clock, dependencies.Store, dependencies.Corrections = fakeClock{}, store, corrections
	dependencies.Meetings = fakeMeetings{mayEdit: mayEdit, meeting: meetings.Meeting{ID: "meeting", Organization: organization}}
	return correctingSetting{corrections: corrections, service: transcripts.NewService(dependencies)}
}

func working() transcripts.Dependencies {
	return transcripts.Dependencies{Randomness: rand.Reader, Sealer: fakeSealer{}}
}

func (s correctingSetting) correct(turn string, version int, text string) (transcripts.Transcript, error) {
	seen := transcripts.SeenTurn{Number: turn, Version: version}
	return s.service.CorrectTurn(context.Background(), organizations.Member{User: "editor"}, organization, "meeting", seen, text)
}

func TestComponentACorrectionIsStoredSealedForItsVersionWithAnAuditRecordAndRead(t *testing.T) {
	s := newCorrectingSetting(true, working())

	first, err := s.correct("2", 0, "  corrigido ")
	second, secondErr := s.correct("2", 1, "de novo")

	if err != nil || secondErr != nil || first.Entries[1].Turn.Text != "corrigido" || second.Entries[1].Turn.Text != "de novo" ||
		second.Entries[1].Turn.Version != 2 || second.Entries[0].Turn.Text != "antes" {
		t.Fatalf("read %+v (%v), then %+v (%v)", first, err, second, secondErr)
	}
	got := s.corrections.stored[1]
	if got.Record.ID == "" || got.Turn != 2 || got.Version != 2 || got.Meeting != "meeting" || got.Organization != organization ||
		string(got.SealedText) != "organization/meeting/turn/2/version/2|de novo" {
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
	if read, err := s.correct("1", 0, " antes\n"); err != nil || read.Entries[0].Turn.Version != 0 || len(s.corrections.stored) != 0 {
		t.Errorf("read %+v (%v), stored %+v", read, err, s.corrections.stored)
	}
}

func TestComponentACorrectionIsRefusedWithItsReason(t *testing.T) {
	for name, c := range map[string]struct {
		mayEdit    bool
		turn, text string
		want       error
	}{
		"reader": {false, "1", "texto", meetings.ErrEditDenied}, "blank": {true, "1", " \n ", transcripts.ErrInvalidTurnText},
		"too long":     {true, "1", strings.Repeat("ã", transcripts.MaxTurnTextLength+1), transcripts.ErrInvalidTurnText},
		"unknown turn": {true, "3", "texto", transcripts.ErrTurnNotFound}, "not a number": {true, "x", "texto", transcripts.ErrTurnNotFound},
	} {
		s := newCorrectingSetting(c.mayEdit, working())
		if _, err := s.correct(c.turn, 0, c.text); !errors.Is(err, c.want) || len(s.corrections.stored) != 0 {
			t.Errorf("%s: %v, stored %+v", name, err, s.corrections.stored)
		}
	}
	if _, err := newCorrectingSetting(true, working()).correct("1", 0, strings.Repeat("ã", transcripts.MaxTurnTextLength)); err != nil {
		t.Errorf("the longest text is refused: %v", err)
	}
}

func TestComponentAFailureWhileCorrectingIsReported(t *testing.T) {
	failure := errors.New("broken")
	unsealed, unnumbered := working(), working()
	unsealed.Sealer, unnumbered.Randomness = fakeSealer{err: failure}, strings.NewReader("")
	for name, dependencies := range map[string]transcripts.Dependencies{"sealer": unsealed, "randomness": unnumbered} {
		s := newCorrectingSetting(true, dependencies)
		if _, err := s.correct("1", 0, "texto"); err == nil || len(s.corrections.stored) != 0 {
			t.Errorf("%s: %v", name, err)
		}
	}
	s := newCorrectingSetting(true, working())
	s.corrections.err = transcripts.ErrTurnChanged
	if _, err := s.correct("1", 0, "texto"); !errors.Is(err, transcripts.ErrTurnChanged) {
		t.Errorf("an outdated version is reported as %v", err)
	}
	s.corrections.store.stored.Turns[0].SealedText = []byte("altered")
	if _, err := s.correct("1", 0, "texto"); err == nil || !strings.Contains(err.Error(), "turn 1:") {
		t.Errorf("an altered text is reported as %v", err)
	}
}

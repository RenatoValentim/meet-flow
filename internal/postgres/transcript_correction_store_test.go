package postgres_test

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const (
	countCorrections       = `SELECT count(*) FROM transcript_corrections WHERE meeting_id = $1`
	countCorrectionRecords = `SELECT count(*) FROM audit_records WHERE meeting_id = $1 AND action = 'transcript_corrected'`
)

func (s expirySetting) revise(ctx context.Context, owner tenant, meeting string, turns ...transcripts.Revision) error {
	return s.store.CorrectTurns(ctx, transcripts.Correction{
		Waiting: claimOf(owner, meeting, storeNow()).Waiting, Turns: turns,
		Record: audit.Record{
			ID: uuid.NewString(), Actor: identity.UserID(s.first.user), Action: audit.ActionTranscriptCorrected,
			OrganizationID: owner.organization, OccurredAt: storeNow(), MeetingID: meeting,
		},
	})
}

func revision(turn, version int, text string) transcripts.Revision {
	return transcripts.Revision{SealedTurn: transcripts.SealedTurn{SealedText: []byte(text), Turn: transcripts.Turn{
		Number: turn, Version: version, Start: time.Duration(turn) * time.Second, End: time.Duration(turn+1) * time.Second, Voice: 1,
		Audio: transcripts.AudioPosition{Segment: 1, Offset: time.Duration(turn) * time.Second},
	}}}
}

func (s expirySetting) correct(ctx context.Context, owner tenant, meeting string, turn, version int, text string) error {
	return s.revise(ctx, owner, meeting, revision(turn, version, text))
}

func (s expirySetting) completed(ctx context.Context, t *testing.T, owner tenant) string {
	t.Helper()
	id := s.seedTranscript(ctx, t, owner, "in_progress", storeNow())
	claim := claimOf(owner, id, storeNow())
	if !s.claim(ctx, t, claim) || !s.complete(ctx, t, completionOf(claim)) {
		t.Fatal("the Transcript was not completed")
	}
	return id
}

func TestIntegrationTheLatestCorrectionIsReadAndTheOriginalAndEveryEarlierOneAreKept(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id, neighbour := s.completed(ctx, t, s.first), s.completed(ctx, t, s.first)

	for _, c := range []struct {
		meeting       string
		turn, version int
		text          string
	}{{neighbour, 1, 1, "elsewhere"}, {neighbour, 1, 2, "elsewhere again"}, {id, 2, 1, "second"}, {id, 2, 2, "second again"}, {id, 1, 1, "first"}} {
		if err := s.correct(ctx, s.first, c.meeting, c.turn, c.version, c.text); err != nil {
			t.Fatalf("correct %+v: %v", c, err)
		}
	}

	turns := s.transcript(ctx, t, s.first, id).Turns
	if len(turns) != 2 || string(turns[0].SealedText) != "first" || turns[0].Version != 1 || string(turns[1].SealedText) != "second again" || turns[1].Version != 2 {
		t.Fatalf("read %+v", turns)
	}
	if turns[1].Unintelligible || turns[1].Number != 2 {
		t.Errorf("a corrected turn is read as %+v", turns[1])
	}
	kept := s.count(ctx, t, `SELECT count(*) FROM transcript_corrections WHERE meeting_id = $1 AND corrected_by IS NOT NULL AND sealed_text IN ('second', 'second again', 'first')`, id)
	original := s.count(ctx, t, `SELECT count(*) FROM transcript_turns WHERE meeting_id = $1 AND sealed_text IN ('one', '')`, id)
	if kept != 3 || original != 2 || s.count(ctx, t, countCorrectionRecords, id) != 3 {
		t.Errorf("%d corrections and %d original turns are kept", kept, original)
	}
}

func TestIntegrationACorrectionOfAnOutdatedVersionStoresNothing(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id := s.completed(ctx, t, s.first)
	unready := s.seedTranscript(ctx, t, s.first, "in_progress", storeNow())
	if err := s.correct(ctx, s.first, id, 1, 1, "kept"); err != nil {
		t.Fatalf("correct: %v", err)
	}

	for name, err := range map[string]error{
		"same version": s.correct(ctx, s.first, id, 1, 1, "late"), "version skipped": s.correct(ctx, s.first, id, 1, 3, "early"),
		"another Organization": s.correct(ctx, s.second, id, 1, 2, "crossed"), "not ready": s.correct(ctx, s.first, unready, 1, 1, "early"),
	} {
		if !errors.Is(err, transcripts.ErrTurnChanged) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if stored, records := s.count(ctx, t, countCorrections, id), s.count(ctx, t, countCorrectionRecords, id); stored != 1 || records != 1 {
		t.Errorf("%d corrections and %d Audit Records", stored, records)
	}
}

func TestIntegrationOfTwoCorrectionsAtTheSameMomentOnlyOneIsStored(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id := s.completed(ctx, t, s.first)
	errs := make([]error, 6)
	var group sync.WaitGroup
	for i := range errs {
		group.Go(func() { errs[i] = s.correct(ctx, s.first, id, 1, 1, "mine") })
	}
	group.Wait()

	refused := 0
	for _, err := range errs {
		if errors.Is(err, transcripts.ErrTurnChanged) {
			refused++
		} else if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	}
	if refused != len(errs)-1 || s.count(ctx, t, countCorrections, id) != 1 {
		t.Errorf("%d refused", refused)
	}
}

func TestIntegrationAChangeKeepsEveryFieldOfItsTurnsAndLeavesOutRemovedOnes(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id, neighbour := s.completed(ctx, t, s.first), s.completed(ctx, t, s.first)
	added := transcripts.Revision{SealedTurn: transcripts.SealedTurn{SealedText: []byte("added"), Turn: transcripts.Turn{
		Number: 3, Version: 1, Start: 500 * time.Millisecond, End: 1500 * time.Millisecond, Voice: 4, Overlapping: true, Unintelligible: true,
		Audio: transcripts.AudioPosition{Segment: 1, Offset: 500 * time.Millisecond},
	}}}
	removed := revision(2, 1, "gone")
	removed.Removed = true
	elsewhere := revision(9, 1, "elsewhere")
	elsewhere.Voice = 9
	first := revision(1, 1, "first")
	first.Start = 0

	if err := errors.Join(s.revise(ctx, s.first, id, first, added, removed), s.revise(ctx, s.first, neighbour, elsewhere)); err != nil {
		t.Fatalf("revise: %v", err)
	}

	found := s.transcript(ctx, t, s.first, id)
	if want := []transcripts.SealedTurn{first.SealedTurn, added.SealedTurn}; !reflect.DeepEqual(found.Turns, want) {
		t.Errorf("read %+v, want %+v", found.Turns, want)
	}
	if found.LastTurn != 3 || found.LastVoice != 4 || s.count(ctx, t, countCorrectionRecords, id) != 1 {
		t.Errorf("last turn %d, last voice %d", found.LastTurn, found.LastVoice)
	}
}

func TestIntegrationAChangeOfSeveralTurnsIsStoredWholeOrNotAtAll(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id := s.completed(ctx, t, s.first)

	err := s.revise(ctx, s.first, id, revision(1, 1, "first"), revision(2, 2, "outdated"))

	if !errors.Is(err, transcripts.ErrTurnChanged) || s.count(ctx, t, countCorrections, id) != 0 || s.count(ctx, t, countCorrectionRecords, id) != 0 {
		t.Errorf("revise: %v, %d corrections", err, s.count(ctx, t, countCorrections, id))
	}
}

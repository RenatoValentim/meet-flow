package transcripts_test

import (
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

type fakeVoiceNames struct {
	store  *fakeStore
	stored []transcripts.VoiceNameChange
	err    error
}

func (f *fakeVoiceNames) ChangeVoiceName(_ context.Context, change transcripts.VoiceNameChange) error {
	f.stored = append(f.stored, change)
	f.store.stored.VoiceNames = slices.DeleteFunc(f.store.stored.VoiceNames, func(named transcripts.SealedVoiceName) bool { return named.Voice == change.Voice })
	if change.SealedName != nil {
		f.store.stored.VoiceNames = append(f.store.stored.VoiceNames, change.SealedVoiceName)
	}
	return f.err
}

type namingSetting struct {
	store   *fakeStore
	names   *fakeVoiceNames
	service *transcripts.Service
}

func newNamingSetting(mayEdit bool) namingSetting {
	third := sealed('3', 2, 3, "c")
	third.Voice = 3
	store := &fakeStore{stored: transcripts.StoredTranscript{
		Status: transcripts.StatusReady, Turns: []transcripts.SealedTurn{sealed('1', 0, 1, "a"), sealed('2', 1, 2, "b"), third},
	}}
	names := &fakeVoiceNames{store: store}
	return namingSetting{store: store, names: names, service: transcripts.NewService(transcripts.Dependencies{
		Clock: fakeClock{}, Randomness: rand.Reader, Store: store, VoiceNames: names, Sealer: fakeSealer{},
		Meetings: fakeMeetings{mayEdit: mayEdit, meeting: meetings.Meeting{ID: "meeting", Organization: organization}},
	})}
}

func (s namingSetting) name(label, name string) (transcripts.Transcript, error) {
	return s.service.NameVoice(context.Background(), organizations.Member{User: "editor"}, organization, "meeting", label, name)
}

func (s namingSetting) unname(label string) (transcripts.Transcript, error) {
	return s.service.UnnameVoice(context.Background(), organizations.Member{User: "editor"}, organization, "meeting", label)
}

func TestComponentANamedVoiceIsStoredSealedWithAnAuditRecordAndCanBeChangedAndTakenBack(t *testing.T) {
	s := newNamingSetting(true)

	first, err := s.name("C", "  Ana Souza ")
	if err != nil || !first.CanCorrect || !reflect.DeepEqual(first.Voices, []transcripts.IdentifiedVoice{{Voice: 1}, {Voice: 3, Name: "Ana Souza"}}) {
		t.Fatalf("named %+v (%v)", first.Voices, err)
	}
	changed, changeErr := s.name("C", "Bia")
	removed, removeErr := s.unname("C")
	if changeErr != nil || removeErr != nil || changed.Voices[1].Name != "Bia" || removed.Voices[1].Name != "" {
		t.Fatalf("changed %+v (%v), removed %+v (%v)", changed.Voices, changeErr, removed.Voices, removeErr)
	}

	got := s.names.stored
	for i, action := range []audit.Action{audit.ActionVoiceNamed, audit.ActionVoiceNamed, audit.ActionVoiceUnnamed} {
		if got[i].Record.ID == "" {
			t.Error("an Audit Record has no identifier")
		}
		got[i].Record.ID = ""
		want := audit.Record{Actor: "editor", Action: action, OrganizationID: "organization", OccurredAt: fakeClock{}.Now(), MeetingID: "meeting"}
		if !reflect.DeepEqual(got[i].Record, want) || got[i].Voice != 3 || got[i].Meeting != "meeting" || got[i].Organization != organization {
			t.Errorf("change %d is %+v", i, got[i])
		}
	}
	if string(got[0].SealedName) != "organization/meeting/voice/3|Ana Souza" || got[2].SealedName != nil {
		t.Errorf("sealed %q and %q", got[0].SealedName, got[2].SealedName)
	}
}

func TestComponentANameThatChangesNothingIsNotStored(t *testing.T) {
	s := newNamingSetting(true)
	if _, err := s.unname("A"); err != nil {
		t.Fatalf("unname: %v", err)
	}
	for range 2 {
		if _, err := s.name("A", "Ana"); err != nil {
			t.Fatalf("name: %v", err)
		}
	}
	if len(s.names.stored) != 1 {
		t.Errorf("stored %+v", s.names.stored)
	}
}

func TestComponentANameNeedsOneToTwoHundredCharacters(t *testing.T) {
	for name, want := range map[string]error{
		"": transcripts.ErrInvalidVoiceName, " \t ": transcripts.ErrInvalidVoiceName, strings.Repeat("é", 201): transcripts.ErrInvalidVoiceName,
		strings.Repeat("é", 200): nil, "x": nil,
	} {
		s := newNamingSetting(true)
		if _, err := s.name("A", name); !errors.Is(err, want) || (want != nil) != (len(s.names.stored) == 0) {
			t.Errorf("%d characters: %v, stored %d", len([]rune(name)), err, len(s.names.stored))
		}
	}
}

func TestComponentOnlyAVoiceHeardInAReadyTranscriptIsNamed(t *testing.T) {
	for _, label := range []string{"B", "D", "a", "", "1", "A ", "AAAAA", "[", "@"} {
		s := newNamingSetting(true)
		if _, err := s.name(label, "Ana"); !errors.Is(err, transcripts.ErrVoiceNotFound) || len(s.names.stored) != 0 {
			t.Errorf("voice %q: %v", label, err)
		}
	}
	unready := newNamingSetting(true)
	unready.store.stored = transcripts.StoredTranscript{Status: transcripts.StatusInProgress}
	if _, err := unready.name("A", "Ana"); !errors.Is(err, transcripts.ErrVoiceNotFound) {
		t.Errorf("unready: %v", err)
	}
}

func TestComponentWhoMayNotEditReadsTheNamesAndChangesNone(t *testing.T) {
	s := newNamingSetting(false)
	s.store.stored.VoiceNames = []transcripts.SealedVoiceName{{Voice: 1, SealedName: []byte("organization/meeting/voice/1|Ana")}}

	_, nameErr := s.name("A", "Bia")
	_, unnameErr := s.unname("A")
	read, err := s.service.Read(context.Background(), organizations.Member{}, organization, "meeting")

	if !errors.Is(nameErr, meetings.ErrEditDenied) || !errors.Is(unnameErr, meetings.ErrEditDenied) || len(s.names.stored) != 0 {
		t.Errorf("name %v, unname %v", nameErr, unnameErr)
	}
	if err != nil || read.CanCorrect || read.Voices[0].Name != "Ana" {
		t.Errorf("read %+v (%v)", read, err)
	}
}

func TestComponentANameMovedFromAnotherVoiceOrMeetingIsNeverShown(t *testing.T) {
	s := newNamingSetting(true)
	s.store.stored.VoiceNames = []transcripts.SealedVoiceName{{Voice: 1, SealedName: []byte("organization/meeting/voice/3|Ana")}}

	_, err := s.service.Read(context.Background(), organizations.Member{}, organization, "meeting")
	_, nameErr := s.name("A", "Bia")

	if err == nil || nameErr == nil {
		t.Errorf("read %v, name %v", err, nameErr)
	}
}

func TestComponentANameThatCannotBeSealedOrStoredIsReported(t *testing.T) {
	unsealed, unstored := newNamingSetting(true), newNamingSetting(true)
	unsealed.service.Sealer = brokenSeal{}
	unstored.names.err = errors.New("database down")

	_, sealErr := unsealed.name("A", "Ana")
	_, storeErr := unstored.name("A", "Ana")

	if sealErr == nil || len(unsealed.names.stored) != 0 || !errors.Is(storeErr, unstored.names.err) {
		t.Errorf("seal %v, store %v", sealErr, storeErr)
	}
}

type brokenSeal struct{ fakeSealer }

func (brokenSeal) Seal([]byte, []byte) ([]byte, error) { return nil, errors.New("no randomness") }

func TestComponentALabelNamesTheVoiceItIsShownFor(t *testing.T) {
	for _, voice := range []transcripts.Voice{1, 2, 26, 27, 52, 53, 702, 703} {
		if parsed, err := transcripts.ParseVoice(voice.Label()); err != nil || parsed != voice {
			t.Errorf("voice %d is shown as %q and read as %d (%v)", voice, voice.Label(), parsed, err)
		}
	}
}

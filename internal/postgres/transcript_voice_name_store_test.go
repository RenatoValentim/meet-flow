package postgres_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const countVoiceNames = `SELECT count(*) FROM transcript_voice_names WHERE meeting_id = $1`

func (s expirySetting) changeVoiceName(ctx context.Context, t *testing.T, owner tenant, meeting string, voice transcripts.Voice, name string) {
	t.Helper()
	change := transcripts.VoiceNameChange{
		Waiting: claimOf(owner, meeting, storeNow()).Waiting, SealedVoiceName: transcripts.SealedVoiceName{Voice: voice},
		Record: audit.Record{
			ID: uuid.NewString(), Actor: identity.UserID(s.first.user), Action: audit.ActionVoiceUnnamed, OrganizationID: owner.organization,
			OccurredAt: storeNow(), MeetingID: meeting,
		},
	}
	if name != "" {
		change.SealedName, change.Record.Action = []byte(name), audit.ActionVoiceNamed
	}
	if err := s.store.ChangeVoiceName(ctx, change); err != nil {
		t.Fatalf("change voice name: %v", err)
	}
}

func (s expirySetting) voiceRecords(ctx context.Context, t *testing.T, meeting string) int {
	t.Helper()
	return s.count(ctx, t, `SELECT count(*) FROM audit_records WHERE meeting_id = $1 AND action IN ('voice_named', 'voice_unnamed')`, meeting)
}

func (s expirySetting) count(ctx context.Context, t *testing.T, query, meeting string) int {
	t.Helper()
	var found int
	if err := s.database.owner.QueryRow(ctx, query, meeting).Scan(&found); err != nil {
		t.Fatalf("count: %v", err)
	}
	return found
}

func TestIntegrationVoiceNamesAreReplacedAndRemovedOneByOneInTheirOwnMeeting(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id := s.seedTranscript(ctx, t, s.first, "ready", storeNow())
	neighbour := s.seedTranscript(ctx, t, s.first, "ready", storeNow())
	for voice, name := range map[transcripts.Voice]string{1: "ana", 2: "bia"} {
		s.changeVoiceName(ctx, t, s.first, id, voice, name)
		s.changeVoiceName(ctx, t, s.first, neighbour, voice, "other "+name)
	}

	s.changeVoiceName(ctx, t, s.first, id, 1, "carla")
	s.changeVoiceName(ctx, t, s.first, id, 2, "")

	want := []transcripts.SealedVoiceName{{Voice: 1, SealedName: []byte("carla")}}
	if found := s.transcript(ctx, t, s.first, id); !reflect.DeepEqual(found.VoiceNames, want) {
		t.Errorf("names %+v, want %+v", found.VoiceNames, want)
	}
	if found := s.transcript(ctx, t, s.first, neighbour); len(found.VoiceNames) != 2 || string(found.VoiceNames[0].SealedName) != "other ana" {
		t.Errorf("another meeting has names %+v", found.VoiceNames)
	}
	if records := s.voiceRecords(ctx, t, id); records != 4 {
		t.Errorf("%d Audit Records, want 4", records)
	}
}

func TestIntegrationAVoiceIsNotNamedFromAnotherOrganizationOrBeforeTheTranscriptIsReady(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id := s.seedTranscript(ctx, t, s.first, "ready", storeNow())
	unready := s.seedTranscript(ctx, t, s.first, "in_progress", storeNow())

	s.changeVoiceName(ctx, t, s.second, id, 1, "crossed")
	s.changeVoiceName(ctx, t, s.first, unready, 1, "early")

	for _, meeting := range []string{id, unready} {
		if names, records := s.count(ctx, t, countVoiceNames, meeting), s.voiceRecords(ctx, t, meeting); names != 0 || records != 0 {
			t.Errorf("%d names and %d Audit Records", names, records)
		}
	}
}

func TestIntegrationDeletingATranscriptDeletesItsTurnsCorrectionsAndVoiceNames(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id := s.completed(ctx, t, s.first)
	s.changeVoiceName(ctx, t, s.first, id, 1, "ana")
	if err := s.correct(ctx, s.first, id, 1, 1, "corrected"); err != nil {
		t.Fatalf("correct: %v", err)
	}

	tag, err := s.database.owner.Exec(ctx, `DELETE FROM transcripts WHERE meeting_id = $1`, id)
	requireExec(t, tag, err)

	if names, turns := s.count(ctx, t, countVoiceNames, id), s.count(ctx, t, `SELECT count(*) FROM transcript_turns WHERE meeting_id = $1`, id); names != 0 || turns != 0 {
		t.Errorf("%d names and %d turns are left", names, turns)
	}
	if left := s.count(ctx, t, countCorrections, id); left != 0 {
		t.Errorf("%d corrections are left", left)
	}
}

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

const (
	audioExpiryScope = "meet_flow.audio_expiry_scope"
	makeRecorded     = `UPDATE meetings SET status = 'recorded', audio_state = $2, recorded_at = $3 WHERE id = $1`
	selectAudioState = `SELECT audio_state FROM meetings WHERE id = $1`
	countExpiryAudit = `SELECT count(*) FROM audit_records WHERE meeting_id = $1 AND action = 'audio_expired' AND actor_user_id IS NULL`
)

type expirySetting struct {
	isolationFixture
	store *postgres.Store
}

func newExpirySetting(ctx context.Context, t *testing.T) expirySetting {
	t.Helper()
	f := newIsolationFixture(ctx, t)
	return expirySetting{isolationFixture: f, store: postgres.NewStore(f.database.restricted)}
}

func (s expirySetting) seedRecorded(ctx context.Context, t *testing.T, owner tenant, state string, recordedAt time.Time) string {
	t.Helper()
	id := uuid.NewString()
	tag, err := s.database.owner.Exec(ctx, seedMeeting, id, owner.organization, owner.department, owner.membership, storeNow())
	requireExec(t, tag, err)
	tag, err = s.database.owner.Exec(ctx, makeRecorded, id, state, recordedAt)
	requireExec(t, tag, err)
	return id
}

func (s expirySetting) audioState(ctx context.Context, t *testing.T, id string) string {
	t.Helper()
	var state string
	if err := s.database.owner.QueryRow(ctx, selectAudioState, id).Scan(&state); err != nil {
		t.Fatalf("read audio state: %v", err)
	}
	return state
}

func (s expirySetting) expiry(owner tenant, id string, at time.Time) meetings.NewExpiry {
	return meetings.NewExpiry{
		Organization: organizations.ID(owner.organization), Meeting: meetings.MeetingID(id), At: at,
		Record: audit.Record{
			ID: uuid.NewString(), Action: audit.ActionAudioExpired, OrganizationID: owner.organization, OccurredAt: at, MeetingID: id,
		},
	}
}

func TestIntegrationAudioDueForExpiryReachesEveryOrganizationAndOnlyAvailableAudioRecordedInTime(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	cutoff := storeNow()
	dueFirst := s.seedRecorded(ctx, t, s.first, "available", cutoff.Add(-time.Hour))
	dueSecond := s.seedRecorded(ctx, t, s.second, "available", cutoff)
	s.seedRecorded(ctx, t, s.first, "available", cutoff.Add(time.Second))
	s.seedRecorded(ctx, t, s.second, "expired", cutoff.Add(-time.Hour))
	s.seedRecorded(ctx, t, s.second, "discarded", cutoff.Add(-time.Hour))
	s.seedMeetings(ctx, t)

	due, err := s.store.AudioDueForExpiry(ctx, cutoff)

	got := map[meetings.ExpiringAudio]bool{}
	for _, audio := range due {
		got[audio] = true
	}
	first := meetings.ExpiringAudio{Organization: organizations.ID(s.first.organization), Meeting: meetings.MeetingID(dueFirst)}
	second := meetings.ExpiringAudio{Organization: organizations.ID(s.second.organization), Meeting: meetings.MeetingID(dueSecond)}
	if err != nil || len(due) != 2 || !got[first] || !got[second] {
		t.Fatalf("due %+v (%v), want %+v and %+v", due, err, first, second)
	}
}

func TestIntegrationExpiringAudioMarksItExpiredAndStoresAnAuditRecordWithoutActorOnce(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id := s.seedRecorded(ctx, t, s.first, "available", storeNow())
	untouched := s.seedRecorded(ctx, t, s.first, "available", storeNow())

	first, firstErr := s.store.ExpireAudio(ctx, s.expiry(s.first, id, storeNow()))
	second, secondErr := s.store.ExpireAudio(ctx, s.expiry(s.first, id, storeNow()))

	var audited int
	if err := s.database.owner.QueryRow(ctx, countExpiryAudit, id).Scan(&audited); err != nil {
		t.Fatalf("count audit records: %v", err)
	}
	if !first || second || firstErr != nil || secondErr != nil || audited != 1 || s.audioState(ctx, t, id) != "expired" ||
		s.audioState(ctx, t, untouched) != "available" {
		t.Fatalf("first %v (%v), second %v (%v), audit records %d", first, firstErr, second, secondErr, audited)
	}
}

func TestIntegrationAnExpiryNamingTheWrongOrganizationChangesNothing(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id := s.seedRecorded(ctx, t, s.first, "available", storeNow())
	crossed := s.expiry(s.first, id, storeNow())
	crossed.Organization = organizations.ID(s.second.organization)

	expired, err := s.store.ExpireAudio(ctx, crossed)

	var audited int
	if countErr := s.database.owner.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE action = 'audio_expired'`).Scan(&audited); countErr != nil {
		t.Fatalf("count audit records: %v", countErr)
	}
	if expired || err != nil || audited != 0 || s.audioState(ctx, t, id) != "available" {
		t.Fatalf("expired %v (%v), audit records %d, state %s", expired, err, audited, s.audioState(ctx, t, id))
	}
}

func TestIntegrationReadingAMeetingTellsWhenItWasRecorded(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	id := s.seedRecorded(ctx, t, s.first, "available", storeNow())
	scheduled := uuid.NewString()
	tag, err := s.database.owner.Exec(ctx, seedMeeting, scheduled, s.first.organization, s.first.department, s.first.membership, storeNow())
	requireExec(t, tag, err)

	recorded, recordedErr := s.store.FindMeeting(ctx, organizations.ID(s.first.organization), meetings.MeetingID(id))
	waiting, waitingErr := s.store.FindMeeting(ctx, organizations.ID(s.first.organization), meetings.MeetingID(scheduled))

	if recordedErr != nil || waitingErr != nil || recorded.RecordedAt == nil || !recorded.RecordedAt.Equal(storeNow()) || waiting.RecordedAt != nil {
		t.Fatalf("recorded %+v (%v), scheduled %+v (%v)", recorded.RecordedAt, recordedErr, waiting.RecordedAt, waitingErr)
	}
}

func TestIntegrationTheExpiryScopeSeesOnlyAvailableRecordedAudioAndChangesNothing(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	s.seedRecorded(ctx, t, s.first, "available", storeNow())
	s.seedRecorded(ctx, t, s.second, "available", storeNow())
	s.seedRecorded(ctx, t, s.second, "expired", storeNow())
	s.seedMeetings(ctx, t)

	s.inScope(ctx, t, audioExpiryScope, "on", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "meetings"); got != 2 {
			t.Errorf("the expiry scope sees %d meetings, want 2", got)
		}
		for _, table := range append(organizationOwnedTables(), "audio_chunks", "recording_segments", "recording_devices", "recording_confirmations") {
			if got := countIn(ctx, t, tx, table); got != 0 {
				t.Errorf("the expiry scope sees %d rows of %s", got, table)
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE meetings SET audio_state = 'expired'`)
		if err != nil || tag.RowsAffected() != 0 {
			t.Errorf("the expiry scope changed %d meetings (%v)", tag.RowsAffected(), err)
		}
	})
	s.inScope(ctx, t, "", "", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "meetings"); got != 0 {
			t.Errorf("%d meetings visible without a scope", got)
		}
	})
}

const makeUploadingWithAvailableAudio = `UPDATE meetings SET status = 'uploading', audio_state = 'available' WHERE id = $1`

func TestIntegrationTheExpiryScopeNeverSeesAMeetingThatIsNotRecordedEvenWithAvailableAudio(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	s.seedRecorded(ctx, t, s.first, "available", storeNow())
	notRecorded := uuid.NewString()
	tag, err := s.database.owner.Exec(ctx, seedMeeting, notRecorded, s.first.organization, s.first.department, s.first.membership, storeNow())
	requireExec(t, tag, err)
	tag, err = s.database.owner.Exec(ctx, makeUploadingWithAvailableAudio, notRecorded)
	requireExec(t, tag, err)

	s.inScope(ctx, t, audioExpiryScope, "on", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "meetings"); got != 1 {
			t.Errorf("the expiry scope sees %d meetings, want only the recorded one", got)
		}
	})
}

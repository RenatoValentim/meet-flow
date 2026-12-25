package postgres_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

func transcriptTables() []string {
	return []string{"transcripts", "transcript_turns", "transcript_voice_names"}
}

func TestIntegrationTranscriptsAndTurnsAreVisibleOnlyInsideTheirOwnOrganization(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	for _, owner := range []tenant{s.first, s.second} {
		id := s.seedTranscript(ctx, t, owner, "ready", storeNow())
		for _, seed := range []string{seedTurn, seedVoiceName, seedCorrection} {
			tag, err := s.database.owner.Exec(ctx, seed, id, owner.organization)
			requireExec(t, tag, err)
		}
	}

	for _, c := range []struct {
		name, setting, value string
		want                 int
	}{
		{"no scope", "", "", 0}, {"platform scope", platformScope, "on", 0}, {"expiry scope", audioExpiryScope, "on", 0},
		{"own organization", activeOrganization, s.first.organization, 1},
	} {
		s.inScope(ctx, t, c.setting, c.value, func(tx pgx.Tx) {
			for _, table := range transcriptTables() {
				if got := countIn(ctx, t, tx, table); got != c.want {
					t.Errorf("%s: %d rows of %s visible, want %d", c.name, got, table, c.want)
				}
			}
		})
	}
}

func TestIntegrationTheTranscriptionScopeSeesOnlyTranscriptsInProgressAndChangesNothing(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	s.seedTranscript(ctx, t, s.first, "in_progress", storeNow())
	s.seedTranscript(ctx, t, s.second, "in_progress", storeNow())
	s.seedTranscript(ctx, t, s.second, "failed", storeNow())
	ready := s.seedTranscript(ctx, t, s.second, "ready", storeNow())
	for _, seed := range []string{seedTurn, seedVoiceName, seedCorrection} {
		tag, err := s.database.owner.Exec(ctx, seed, ready, s.second.organization)
		requireExec(t, tag, err)
	}

	s.inScope(ctx, t, transcriptionScope, "on", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "transcripts"); got != 2 {
			t.Errorf("the transcription scope sees %d Transcripts, want 2", got)
		}
		for _, table := range append(organizationOwnedTables(), "meetings", "transcript_turns", "transcript_voice_names", "transcript_corrections", "audio_chunks", "recording_segments") {
			if got := countIn(ctx, t, tx, table); got != 0 {
				t.Errorf("the transcription scope sees %d rows of %s", got, table)
			}
		}
		for _, change := range []string{`UPDATE transcripts SET status = 'failed'`, `DELETE FROM transcripts`} {
			tag, err := tx.Exec(ctx, change)
			if err != nil || tag.RowsAffected() != 0 {
				t.Errorf("%s changed %d rows (%v)", change, tag.RowsAffected(), err)
			}
		}
	})
	s.inScope(ctx, t, "", "", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "transcripts"); got != 0 {
			t.Errorf("%d Transcripts in progress visible without a scope", got)
		}
	})
}

func TestIntegrationAnActiveOrganizationCannotWriteATranscriptOrATurnForAnother(t *testing.T) {
	ctx := context.Background()
	s := newExpirySetting(ctx, t)
	recorded := s.seedRecorded(ctx, t, s.first, "available", storeNow())
	ready := s.seedTranscript(ctx, t, s.first, "ready", storeNow())

	s.inScope(ctx, t, activeOrganization, s.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, seedTranscript, recorded, s.second.organization, "in_progress", storeNow())
		requireRowSecurityRefusal(t, "transcript", err)
	})
	s.inScope(ctx, t, activeOrganization, s.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, seedTurn, ready, s.second.organization)
		requireRowSecurityRefusal(t, "turn", err)
	})
	s.inScope(ctx, t, activeOrganization, s.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, seedVoiceName, ready, s.second.organization)
		requireRowSecurityRefusal(t, "voice name", err)
	})
	tag, err := s.database.owner.Exec(ctx, seedTurn, ready, s.first.organization)
	requireExec(t, tag, err)
	s.inScope(ctx, t, activeOrganization, s.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, writeCorrection, ready, s.second.organization, s.first.user)
		requireRowSecurityRefusal(t, "correction", err)
	})
}

func TestIntegrationTranscriptTablesAreForcedUnderRowLevelSecurityAndTurnsAndCorrectionsAreNeverChangedOrDeleted(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)

	for _, table := range append(transcriptTables(), "transcript_corrections") {
		var enabled, forced bool
		err := f.database.owner.QueryRow(ctx, `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = $1::regclass`, table).Scan(&enabled, &forced)
		if err != nil || !enabled || !forced {
			t.Errorf("%s: enabled %v, forced %v, error %v", table, enabled, forced, err)
		}
	}
	for _, table := range []string{"transcript_turns", "transcript_corrections"} {
		for _, privilege := range []string{"UPDATE", "DELETE", "TRUNCATE"} {
			var held bool
			err := f.database.restricted.QueryRow(ctx, `SELECT has_table_privilege(current_user, $1, $2)`, table, privilege).Scan(&held)
			if err != nil || held {
				t.Errorf("%s of %s: held = %v, error %v", privilege, table, held, err)
			}
		}
	}
}

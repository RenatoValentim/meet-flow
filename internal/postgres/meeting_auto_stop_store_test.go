package postgres_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

const (
	startRecordingOfMeetings = `UPDATE meetings SET status = 'recording' WHERE organization_id = $1`
	updateInPlatformScope    = `UPDATE meetings SET title = 'changed'`
)

func TestIntegrationThePlatformScopeSeesOnlyRecordingAndPausedMeetingsAndChangesNothing(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedConfirmations(ctx, t)
	tag, err := f.database.owner.Exec(ctx, startRecordingOfMeetings, f.first.organization)
	requireExec(t, tag, err)

	f.inScope(ctx, t, platformScope, "on", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "meetings"); got != 1 {
			t.Errorf("platform scope sees %d meetings, want only the recording one", got)
		}
		tag, err := tx.Exec(ctx, updateInPlatformScope)
		if err != nil || tag.RowsAffected() != 0 {
			t.Errorf("platform scope changed %d meetings, error %v", tag.RowsAffected(), err)
		}
	})
	f.inScope(ctx, t, "", "", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "meetings"); got != 0 {
			t.Errorf("no scope sees %d meetings", got)
		}
	})
}

const setMeetingStatusOfOrganization = `UPDATE meetings SET status = $2 WHERE organization_id = $1`

func TestIntegrationOverdueRecordingsListsRecordingAndPausedMeetingsAndNoOtherStatus(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedConfirmations(ctx, t)
	store := postgres.NewStore(f.database.restricted)
	later := time.Now().Add(time.Hour)

	for _, c := range []struct {
		first, second string
		want          int
	}{
		{"uploading", "paused", 1}, {"recording", "uploading", 1}, {"uploading", "uploading", 0}, {"recording", "paused", 2},
	} {
		for organization, status := range map[string]string{f.first.organization: c.first, f.second.organization: c.second} {
			tag, err := f.database.owner.Exec(ctx, setMeetingStatusOfOrganization, organization, status)
			requireExec(t, tag, err)
		}

		overdue, err := store.OverdueRecordings(ctx, later)

		if err != nil || len(overdue) != c.want {
			t.Errorf("%s and %s: overdue %+v (%v), want %d", c.first, c.second, overdue, err, c.want)
		}
	}
}

func TestIntegrationAnAutomaticStopOfASegmentWithAHoleReachesRecordedAndShowsTheHoleAsAGap(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "secret")
	for _, number := range []int{1, 3} {
		if err := s.accept(ctx, t, 1, number, time.Duration(number-1)*5*time.Second); err != nil {
			t.Fatalf("accept: %v", err)
		}
	}
	stopping, err := s.store.RecordingToStop(ctx, s.meeting.Organization, s.meeting.ID)
	if err != nil {
		t.Fatalf("recording to stop: %v", err)
	}
	finish := meetings.NewFinish{
		Organization: s.meeting.Organization, Meeting: s.meeting.ID, At: storeNow().Add(time.Minute),
		Segments: meetings.DeclarationOf(stopping.Chunks),
		Record:   meetingRecordFor(s.first, s.meeting, audit.ActionRecordingStoppedAutomatically),
	}

	finished, err := s.store.FinishRecording(ctx, finish)

	wantHole := meetings.Span{Start: 5 * time.Second, End: 10 * time.Second}
	if err != nil || finished.Status != meetings.StatusRecorded || !slices.Contains(gapsOf(t, ctx, s), wantHole) {
		t.Fatalf("finish %+v (%v), gaps %+v, want %+v among them", finished, err, gapsOf(t, ctx, s), wantHole)
	}
}

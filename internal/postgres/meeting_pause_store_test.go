package postgres_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	selectPauseTimes  = `SELECT paused_at, resumed_at FROM recording_pauses WHERE meeting_id = $1 ORDER BY paused_at`
	countPauseAudit   = `SELECT count(*) FROM audit_records WHERE meeting_id = $1 AND action <> 'recording_started'`
	insertScopedPause = `INSERT INTO recording_pauses (id, organization_id, meeting_id, paused_at)
		SELECT $3, $2, mt.id, now() FROM meetings mt WHERE mt.organization_id = $1`
	seedPause = `INSERT INTO recording_pauses (id, organization_id, meeting_id, paused_at)
		SELECT $2, mt.organization_id, mt.id, now() FROM meetings mt WHERE mt.organization_id = $1`
)

func (s participantSetting) transition(at time.Time) meetings.RecordingTransition {
	return meetings.RecordingTransition{ID: uuid.NewString(), Organization: s.meeting.Organization, Meeting: s.meeting.ID, At: at}
}

func (s participantSetting) recordingMeeting(ctx context.Context, t *testing.T) {
	t.Helper()
	notice := publishOrganization(ctx, t, s.store, s.first, "Own 1")
	if _, err := s.store.StartRecording(ctx, s.recording(notice.ID)); err != nil {
		t.Fatalf("start: %v", err)
	}
}

func TestIntegrationPausingAndResumingMoveTheMeetingAndKeepTheTimesWithNoAuditRecord(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.recordingMeeting(ctx, t)
	pausedAt, resumedAt := storeNow().Add(time.Minute), storeNow().Add(4*time.Minute)

	paused, pauseErr := s.store.PauseRecording(ctx, s.transition(pausedAt))
	resumed, resumeErr := s.store.ResumeRecording(ctx, s.transition(resumedAt))
	pausedAgain, againErr := s.store.PauseRecording(ctx, s.transition(resumedAt.Add(time.Minute)))

	if pauseErr != nil || paused.Status != meetings.StatusPaused || resumeErr != nil || resumed.Status != meetings.StatusRecording ||
		againErr != nil || pausedAgain.Status != meetings.StatusPaused {
		t.Fatalf("paused %+v (%v), resumed %+v (%v), again %+v (%v)", paused, pauseErr, resumed, resumeErr, pausedAgain, againErr)
	}
	rows, err := s.database.owner.Query(ctx, selectPauseTimes, string(s.meeting.ID))
	if err != nil {
		t.Fatalf("read pauses: %v", err)
	}
	defer rows.Close()
	var closed, open int
	for rows.Next() {
		var from time.Time
		var to *time.Time
		if err := rows.Scan(&from, &to); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if to == nil {
			open++
		} else if from.Equal(pausedAt) && to.Equal(resumedAt) {
			closed++
		}
	}
	var audited int
	if err := s.database.owner.QueryRow(ctx, countPauseAudit, string(s.meeting.ID)).Scan(&audited); err != nil {
		t.Fatalf("count: %v", err)
	}
	if closed != 1 || open != 1 || audited != 0 {
		t.Fatalf("closed %d, open %d, audit records %d", closed, open, audited)
	}
}

func TestIntegrationPausingAndResumingRefuseTheWrongStateNamingTheCurrentOne(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)

	_, pauseScheduled := s.store.PauseRecording(ctx, s.transition(storeNow()))
	_, resumeScheduled := s.store.ResumeRecording(ctx, s.transition(storeNow()))
	s.recordingMeeting(ctx, t)
	_, resumeRecording := s.store.ResumeRecording(ctx, s.transition(storeNow()))
	_, first := s.store.PauseRecording(ctx, s.transition(storeNow()))
	_, second := s.store.PauseRecording(ctx, s.transition(storeNow()))
	missing := s.transition(storeNow())
	missing.Meeting = meetings.MeetingID(uuid.NewString())
	_, absent := s.store.PauseRecording(ctx, missing)

	for name, c := range map[string]struct {
		err     error
		want    error
		current meetings.Status
	}{
		"pause scheduled":  {pauseScheduled, meetings.ErrMeetingNotRecording, meetings.StatusScheduled},
		"resume scheduled": {resumeScheduled, meetings.ErrMeetingNotPaused, meetings.StatusScheduled},
		"resume recording": {resumeRecording, meetings.ErrMeetingNotPaused, meetings.StatusRecording},
		"pause twice":      {second, meetings.ErrMeetingNotRecording, meetings.StatusPaused},
	} {
		var refusal meetings.StateRefusal
		if !errors.Is(c.err, c.want) || !errors.As(c.err, &refusal) || refusal.Current != c.current {
			t.Errorf("%s: error %v", name, c.err)
		}
	}
	if first != nil || !errors.Is(absent, meetings.ErrMeetingNotFound) {
		t.Errorf("first pause %v, absent meeting %v", first, absent)
	}
}

func TestIntegrationConcurrentPausesOpenExactlyOnePause(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.recordingMeeting(ctx, t)
	var wait sync.WaitGroup
	results := make(chan error, 6)
	for range 6 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, err := s.store.PauseRecording(ctx, s.transition(storeNow()))
			results <- err
		}()
	}
	wait.Wait()
	close(results)

	var accepted int
	for err := range results {
		if err == nil {
			accepted++
		} else if !errors.Is(err, meetings.ErrMeetingNotRecording) {
			t.Errorf("error %v", err)
		}
	}
	var pauses int
	if err := s.database.owner.QueryRow(ctx, `SELECT count(*) FROM recording_pauses`).Scan(&pauses); err != nil {
		t.Fatalf("count: %v", err)
	}
	if accepted != 1 || pauses != 1 {
		t.Fatalf("accepted %d, pauses %d", accepted, pauses)
	}
}

func TestIntegrationAPausedMeetingStillTakesEditsAndRefusesCancellation(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.recordingMeeting(ctx, t)
	if _, err := s.store.PauseRecording(ctx, s.transition(storeNow())); err != nil {
		t.Fatalf("pause: %v", err)
	}

	update := updateOfMeeting(s.first, s.meeting)
	edited, editErr := s.store.UpdateMeeting(ctx, update)
	_, cancelErr := s.store.CancelMeeting(ctx, meetings.MeetingCancellation{
		Organization: s.meeting.Organization, ID: s.meeting.ID, Record: meetingRecordFor(s.first, s.meeting, audit.ActionMeetingCancelled),
	})

	if editErr != nil || edited.Title != "Retro" || edited.Status != meetings.StatusPaused || !errors.Is(cancelErr, meetings.ErrMeetingNotScheduled) {
		t.Fatalf("edited %+v (%v), cancel error %v", edited, editErr, cancelErr)
	}
}

func TestIntegrationPausesAreVisibleOnlyInsideTheirOwnOrganizationAndNeverWrittenForAnother(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedMeetings(ctx, t)
	for _, owner := range []tenant{f.first, f.second} {
		tag, err := f.database.owner.Exec(ctx, seedPause, owner.organization, uuid.NewString())
		requireExec(t, tag, err)
	}

	f.inScope(ctx, t, "", "", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "recording_pauses"); got != 0 {
			t.Errorf("%d rows visible without a scope", got)
		}
	})
	f.inScope(ctx, t, platformScope, "on", func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "recording_pauses"); got != 0 {
			t.Errorf("platform scope sees %d rows", got)
		}
	})
	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		if got := countIn(ctx, t, tx, "recording_pauses"); got != 1 {
			t.Errorf("%d rows visible, want 1", got)
		}
	})
	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, insertScopedPause, f.first.organization, f.second.organization, uuid.NewString())
		requireRowSecurityRefusal(t, "recording pause", err)
	})
}

func TestIntegrationPausesAreForcedUnderRowLevelSecurityAndOnlyTheResumeTimeChanges(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)

	var enabled, forced bool
	err := f.database.owner.QueryRow(ctx,
		`SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = 'recording_pauses'::regclass`).Scan(&enabled, &forced)
	if err != nil || !enabled || !forced {
		t.Fatalf("enabled %v, forced %v, error %v", enabled, forced, err)
	}
	for _, privilege := range []string{"DELETE", "TRUNCATE"} {
		var held bool
		err := f.database.restricted.QueryRow(ctx, `SELECT has_table_privilege(current_user, 'recording_pauses', $1)`, privilege).Scan(&held)
		if err != nil || held {
			t.Errorf("%s: held = %v, error %v", privilege, held, err)
		}
	}
	for column, want := range map[string]bool{"resumed_at": true, "paused_at": false, "meeting_id": false, "organization_id": false} {
		var held bool
		err := f.database.restricted.QueryRow(ctx, `SELECT has_column_privilege(current_user, 'recording_pauses', $1, 'UPDATE')`, column).Scan(&held)
		if err != nil || held != want {
			t.Errorf("update %s: held = %v, error %v, want %v", column, held, err, want)
		}
	}
}

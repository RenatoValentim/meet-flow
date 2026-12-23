package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const countTakeoverAudit = `SELECT count(*) FROM audit_records WHERE meeting_id = $1 AND action = 'recording_taken_over'`

func (s participantSetting) takeover(secret string) meetings.NewTakeover {
	return meetings.NewTakeover{
		Organization: s.meeting.Organization, Meeting: s.meeting.ID, DeviceSecretHash: meetings.HashDeviceSecret(secret),
		Record: meetingRecordFor(s.first, s.meeting, audit.ActionRecordingTakenOver),
	}
}

func TestIntegrationATakeoverReplacesTheDeviceHashAndStoresItsAuditRecordTogether(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "first")
	_, err := s.store.TakeOverRecording(ctx, s.takeover("second"))
	if _, pauseErr := s.store.PauseRecording(ctx, s.transition(storeNow())); err != nil || pauseErr != nil {
		t.Fatalf("takeover %v, pause %v", err, pauseErr)
	}
	_, err = s.store.TakeOverRecording(ctx, s.takeover("third"))

	got, readErr := s.store.DeviceSecretHash(ctx, s.meeting.Organization, s.meeting.ID)
	var audited int
	if countErr := s.database.owner.QueryRow(ctx, countTakeoverAudit, string(s.meeting.ID)).Scan(&audited); countErr != nil {
		t.Fatalf("count: %v", countErr)
	}
	if err != nil || readErr != nil || got != meetings.HashDeviceSecret("third") || audited != 2 {
		t.Fatalf("error %v (%v), hash %x, audit records %d", err, readErr, got, audited)
	}
}

func TestIntegrationATakeoverIsRefusedOutsideRecordingAndPausedAndChangesNothing(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)

	_, scheduled := s.store.TakeOverRecording(ctx, s.takeover("second"))
	missing := s.takeover("second")
	missing.Meeting = "00000000-0000-4000-8000-000000000000"
	_, absent := s.store.TakeOverRecording(ctx, missing)
	elsewhere := s.takeover("second")
	elsewhere.Organization = organizations.ID(s.second.organization)
	_, crossed := s.store.TakeOverRecording(ctx, elsewhere)

	var refusal meetings.StateRefusal
	if !errors.Is(scheduled, meetings.ErrMeetingNotAcceptingAudio) || !errors.As(scheduled, &refusal) || refusal.Current != meetings.StatusScheduled ||
		!errors.Is(absent, meetings.ErrMeetingNotFound) || !errors.Is(crossed, meetings.ErrMeetingNotFound) {
		t.Fatalf("scheduled %v, absent %v, crossed %v", scheduled, absent, crossed)
	}
	var audited int
	if err := s.database.owner.QueryRow(ctx, countTakeoverAudit, string(s.meeting.ID)).Scan(&audited); err != nil || audited != 0 {
		t.Fatalf("audit records %d, error %v", audited, err)
	}
}

func TestIntegrationTheApplicationMayChangeOnlyTheSecretHashOfARecordingDevice(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	for column, want := range map[string]bool{"secret_hash": true, "meeting_id": false, "organization_id": false, "created_at": false} {
		var held bool
		err := f.database.restricted.QueryRow(ctx,
			`SELECT has_column_privilege(current_user, 'recording_devices', $1, 'UPDATE')`, column).Scan(&held)
		if err != nil || held != want {
			t.Errorf("%s: held = %v, want %v, error %v", column, held, want, err)
		}
	}
}

func TestIntegrationAnActiveOrganizationChangesOnlyItsOwnRecordingDevices(t *testing.T) {
	ctx := context.Background()
	f := newIsolationFixture(ctx, t)
	f.seedDevices(ctx, t)

	f.inScope(ctx, t, activeOrganization, f.first.organization, func(tx pgx.Tx) {
		tag, err := tx.Exec(ctx, `UPDATE recording_devices SET secret_hash = decode(repeat('cd', 32), 'hex')`)
		if err != nil || tag.RowsAffected() != 1 {
			t.Errorf("changed %d rows, error %v, want 1", tag.RowsAffected(), err)
		}
	})
}

type closedSegment struct {
	Segment int
	Chunks  int
	End     time.Duration
}

func (s participantSetting) closedSegments(ctx context.Context, t *testing.T) []closedSegment {
	t.Helper()
	rows, err := s.database.owner.Query(ctx, `SELECT segment, chunks, end_offset_ms FROM recording_segments WHERE meeting_id = $1 ORDER BY segment`, string(s.meeting.ID))
	if err != nil {
		t.Fatalf("read segments: %v", err)
	}
	segments, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (closedSegment, error) {
		var segment closedSegment
		var end int64
		err := row.Scan(&segment.Segment, &segment.Chunks, &end)
		segment.End = time.Duration(end) * time.Millisecond
		return segment, err
	})
	if err != nil {
		t.Fatalf("collect segments: %v", err)
	}
	return segments
}

func (s participantSetting) accept(ctx context.Context, t *testing.T, segment, number int, offset time.Duration) error {
	t.Helper()
	chunk := s.chunk(segment, number, "audio")
	chunk.Offset = offset
	_, err := s.store.AcceptChunk(ctx, chunk, func(context.Context) error { return nil })
	return err
}

func TestIntegrationATakeoverClosesTheSegmentsOfThePreviousDeviceAtWhatTheServerHoldsAndTellsTheNextFreeSegment(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "first")
	for _, held := range []struct {
		segment, number int
		offset          time.Duration
	}{{1, 1, 0}, {1, 2, 5 * time.Second}, {2, 1, 30 * time.Second}} {
		if err := s.accept(ctx, t, held.segment, held.number, held.offset); err != nil {
			t.Fatalf("accept: %v", err)
		}
	}

	next, err := s.store.TakeOverRecording(ctx, s.takeover("second"))

	want := []closedSegment{{1, 2, 10 * time.Second}, {2, 1, 30*time.Second + time.Millisecond}}
	got := s.closedSegments(ctx, t)
	if err != nil || next != 3 || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("next %d, error %v, closed %+v, want %+v", next, err, got, want)
	}
}

func TestIntegrationATakeoverBeforeAnyChunkClosesNothingAndTheNextSegmentIsTheFirst(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "first")

	next, err := s.store.TakeOverRecording(ctx, s.takeover("second"))

	if err != nil || next != 1 || len(s.closedSegments(ctx, t)) != 0 {
		t.Fatalf("next %d, error %v, closed %+v", next, err, s.closedSegments(ctx, t))
	}
}

func TestIntegrationAClosedSegmentTakesNoMoreChunksWhileTheMeetingRecords(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "first")
	if err := s.accept(ctx, t, 1, 1, 0); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if _, err := s.store.TakeOverRecording(ctx, s.takeover("second")); err != nil {
		t.Fatalf("takeover: %v", err)
	}

	late := s.accept(ctx, t, 1, 2, 5*time.Second)
	again := s.accept(ctx, t, 1, 1, 0)

	if !errors.Is(late, meetings.ErrChunkNotExpected) || again != nil || s.chunkRows(ctx, t) != 1 {
		t.Fatalf("late chunk %v, repeated chunk %v, chunks %d", late, again, s.chunkRows(ctx, t))
	}
}

func TestIntegrationAFinishDeclaringOnlyTheNewDeviceSegmentsRecordsTheMeetingWithTheGapOfTheLostAudio(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "first")
	if err := s.accept(ctx, t, 1, 1, 0); err != nil {
		t.Fatalf("accept: %v", err)
	}
	next, err := s.store.TakeOverRecording(ctx, s.takeover("second"))
	if err != nil || s.accept(ctx, t, next, 1, 40*time.Second) != nil {
		t.Fatalf("takeover %d (%v)", next, err)
	}
	finish := meetings.NewFinish{
		Organization: s.meeting.Organization, Meeting: s.meeting.ID, At: storeNow().Add(time.Minute),
		Segments: []meetings.SegmentDeclaration{{Segment: next, Chunks: 1, End: 45 * time.Second}},
		Record:   meetingRecordFor(s.first, s.meeting, audit.ActionRecordingFinished),
	}

	finished, err := s.store.FinishRecording(ctx, finish)
	timeline, timelineErr := s.store.RecordingTimeline(ctx, s.meeting.Organization, s.meeting.ID)

	if err != nil || timelineErr != nil || finished.Status != meetings.StatusRecorded || len(timeline.Segments) != 2 {
		t.Fatalf("finish %+v (%v), timeline %+v (%v)", finished, err, timeline, timelineErr)
	}
	if got := meetings.CoverageOf(timeline.Segments, timeline.Pauses, timeline.End); len(got.Gaps) == 0 {
		t.Fatalf("the audio the old device never sent shows no gap: %+v", got)
	}
}

func TestIntegrationASecondTakeoverClosesOnlyTheSegmentsStillOpen(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	s.startRecordingWithDevice(ctx, t, "first")
	if err := s.accept(ctx, t, 1, 1, 0); err != nil {
		t.Fatalf("accept: %v", err)
	}
	first, err := s.store.TakeOverRecording(ctx, s.takeover("second"))
	if err != nil || s.accept(ctx, t, first, 1, 40*time.Second) != nil {
		t.Fatalf("first takeover %d (%v)", first, err)
	}

	second, err := s.store.TakeOverRecording(ctx, s.takeover("third"))

	closed := s.closedSegments(ctx, t)
	if err != nil || first != 2 || second != 3 || len(closed) != 2 || closed[0].Segment != 1 || closed[1].Segment != 2 {
		t.Fatalf("segments %d then %d, error %v, closed %+v", first, second, err, closed)
	}
}

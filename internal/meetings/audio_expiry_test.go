package meetings_test

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

type expiryLog struct{ steps []string }

type fakeExpiry struct {
	log       *expiryLog
	due       []meetings.ExpiringAudio
	listErr   error
	cutoff    time.Time
	markErr   map[meetings.MeetingID]error
	alreadyOn map[meetings.MeetingID]bool
	marked    []meetings.NewExpiry
}

func (f *fakeExpiry) AudioDueForExpiry(_ context.Context, recordedUntil time.Time) ([]meetings.ExpiringAudio, error) {
	f.cutoff = recordedUntil
	return f.due, f.listErr
}

func (f *fakeExpiry) ExpireAudio(_ context.Context, expiry meetings.NewExpiry) (bool, error) {
	f.log.steps = append(f.log.steps, "mark "+string(expiry.Meeting))
	if err := f.markErr[expiry.Meeting]; err != nil {
		return false, err
	}
	f.marked = append(f.marked, expiry)
	return !f.alreadyOn[expiry.Meeting], nil
}

type fakeDeletingAudio struct {
	fakeAudio
	log     *expiryLog
	failFor map[meetings.MeetingID]error
}

func (f *fakeDeletingAudio) DeleteMeetingAudio(_ context.Context, _ organizations.ID, meeting meetings.MeetingID) error {
	f.log.steps = append(f.log.steps, "delete "+string(meeting))
	return f.failFor[meeting]
}

func newExpiryService(due ...meetings.MeetingID) (*meetings.Service, *fakeExpiry, *fakeDeletingAudio) {
	log := &expiryLog{}
	expiry := &fakeExpiry{log: log, markErr: map[meetings.MeetingID]error{}, alreadyOn: map[meetings.MeetingID]bool{}}
	for _, id := range due {
		expiry.due = append(expiry.due, meetings.ExpiringAudio{Organization: organization, Meeting: id})
	}
	audio := &fakeDeletingAudio{log: log, failFor: map[meetings.MeetingID]error{}}
	service := meetings.NewService(meetings.Dependencies{Clock: fakeClock{}, Randomness: rand.Reader, Expiry: expiry, Audio: audio})
	return service, expiry, audio
}

func TestComponentExpiryAsksForMeetingsRecordedThirtyDaysAgoOrEarlier(t *testing.T) {
	service, expiry, _ := newExpiryService()

	result, err := service.ExpireAudio(context.Background())

	if err != nil || result.Expired != 0 || !expiry.cutoff.Equal(now().Add(-30*24*time.Hour)) {
		t.Fatalf("result %+v (%v), cutoff %v", result, err, expiry.cutoff)
	}
}

func TestComponentExpiryRemovesTheFilesBeforeMarkingTheAudioExpiredAndRecordsIdentifiersOnly(t *testing.T) {
	service, expiry, audio := newExpiryService("m1", "m2")

	result, err := service.ExpireAudio(context.Background())

	want := []string{"delete m1", "mark m1", "delete m2", "mark m2"}
	if err != nil || result.Expired != 2 || len(result.Failures) != 0 || len(audio.log.steps) != 4 {
		t.Fatalf("result %+v (%v), steps %v", result, err, audio.log.steps)
	}
	for i, step := range want {
		if audio.log.steps[i] != step {
			t.Fatalf("steps %v, want %v", audio.log.steps, want)
		}
	}
	got := expiry.marked[0]
	if got.Organization != organization || got.Meeting != "m1" || !got.At.Equal(now()) {
		t.Fatalf("expiry %+v", got)
	}
	record := got.Record
	if record.Action != audit.ActionAudioExpired || record.Actor != "" || record.MeetingID != "m1" || record.OrganizationID != string(organization) ||
		record.ID == "" || !record.OccurredAt.Equal(now()) || len(record.ChangedFields) != 0 || record.ID == expiry.marked[1].Record.ID {
		t.Fatalf("audit record %+v", record)
	}
}

func TestComponentAFailureToRemoveFilesLeavesTheAudioAvailableReportsItAndMovesOnToTheNextMeeting(t *testing.T) {
	service, expiry, audio := newExpiryService("m1", "m2")
	audio.failFor["m1"] = errors.New("disk gone")

	result, err := service.ExpireAudio(context.Background())

	if err != nil || result.Expired != 1 || len(result.Failures) != 1 {
		t.Fatalf("result %+v (%v)", result, err)
	}
	failure := result.Failures[0]
	if failure.Meeting != "m1" || failure.Organization != organization || !errors.Is(failure.Err, audio.failFor["m1"]) {
		t.Fatalf("failure %+v", failure)
	}
	if len(expiry.marked) != 1 || expiry.marked[0].Meeting != "m2" {
		t.Fatalf("marked %+v", expiry.marked)
	}
}

func TestComponentAFailureToMarkTheAudioExpiredIsReportedAndRetriedByTheNextRun(t *testing.T) {
	service, expiry, audio := newExpiryService("m1")
	expiry.markErr["m1"] = errors.New("database down")

	result, err := service.ExpireAudio(context.Background())

	if err != nil || result.Expired != 0 || len(result.Failures) != 1 || !errors.Is(result.Failures[0].Err, expiry.markErr["m1"]) {
		t.Fatalf("result %+v (%v)", result, err)
	}
	expiry.markErr["m1"] = nil
	again, err := service.ExpireAudio(context.Background())
	if err != nil || again.Expired != 1 || len(audio.log.steps) != 4 {
		t.Fatalf("second run %+v (%v), steps %v", again, err, audio.log.steps)
	}
}

func TestComponentAudioAlreadyExpiredByAnotherRunIsNotCountedAgain(t *testing.T) {
	service, expiry, _ := newExpiryService("m1")
	expiry.alreadyOn["m1"] = true

	result, err := service.ExpireAudio(context.Background())

	if err != nil || result.Expired != 0 || len(result.Failures) != 0 {
		t.Fatalf("result %+v (%v)", result, err)
	}
}

func TestComponentExpiryReturnsTheErrorWhenTheDueMeetingsCannotBeListed(t *testing.T) {
	service, expiry, _ := newExpiryService()
	expiry.listErr = errors.New("database down")

	_, err := service.ExpireAudio(context.Background())

	if !errors.Is(err, expiry.listErr) {
		t.Fatalf("error %v", err)
	}
}

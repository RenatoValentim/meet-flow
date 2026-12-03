package postgres_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	selectConfirmation = `SELECT membership_id::text, COALESCE(organization_notice_id::text, ''), COALESCE(platform_notice_id::text, ''),
		notice_version, confirmed_at FROM recording_confirmations WHERE meeting_id = $1`
	countAttendances = `SELECT count(*) FROM recording_attendances a JOIN recording_confirmations c ON c.id = a.confirmation_id
		WHERE c.meeting_id = $1`
)

func (s participantSetting) recording(notice meetings.NoticeID, present ...meetings.ParticipantID) meetings.NewRecording {
	return meetings.NewRecording{
		ID: uuid.NewString(), Organization: s.meeting.Organization, Meeting: s.meeting.ID, Membership: s.meeting.Organizer,
		Notice: notice, Present: present, ConfirmedAt: storeNow(),
		Record: meetingRecordFor(s.first, s.meeting, audit.ActionRecordingStarted),
	}
}

func (s participantSetting) status(ctx context.Context, t *testing.T) meetings.Status {
	t.Helper()
	found, err := s.store.FindMeeting(ctx, s.meeting.Organization, s.meeting.ID)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	return found.Status
}

func (s participantSetting) confirmations(ctx context.Context, t *testing.T) int {
	t.Helper()
	var count int
	if err := s.database.owner.QueryRow(ctx, `SELECT count(*) FROM recording_confirmations`).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	return count
}

func (s participantSetting) addExternal(ctx context.Context, t *testing.T, name string) meetings.ParticipantID {
	t.Helper()
	added, err := s.store.AddParticipant(ctx, s.meeting.Organization, s.meeting.ID, meetings.Participant{Name: name}, storeNow(), auditChange(s))
	if err != nil || added.ID == "" {
		t.Fatalf("add %s: %+v, %v", name, added, err)
	}
	return added.ID
}

func TestIntegrationStartingRecordsWhoConfirmedWhichNoticeVersionAndWhoWasPresentAndMovesTheMeetingToRecording(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	publishOrganization(ctx, t, s.store, s.first, "Own 1")
	current := publishOrganization(ctx, t, s.store, s.first, "Own 2")
	ana, bruno := s.addExternal(ctx, t, "Ana"), s.addExternal(ctx, t, "Bruno")

	confirmed, err := s.store.StartRecording(ctx, s.recording(current.ID, ana))

	if err != nil || confirmed.NoticeID != current.ID || confirmed.NoticeVersion != 2 || confirmed.NoticeSource != meetings.NoticeSourceOrganization ||
		confirmed.Membership != s.meeting.Organizer || !confirmed.ConfirmedAt.Equal(storeNow()) || len(confirmed.Present) != 1 || confirmed.Present[0] != ana {
		t.Fatalf("confirmed %+v, error %v", confirmed, err)
	}
	var membership, organizationNotice, platformNotice string
	var version, present int
	var at = storeNow()
	if err := s.database.owner.QueryRow(ctx, selectConfirmation, string(s.meeting.ID)).Scan(&membership, &organizationNotice, &platformNotice, &version, &at); err != nil {
		t.Fatalf("read confirmation: %v", err)
	}
	if err := s.database.owner.QueryRow(ctx, countAttendances, string(s.meeting.ID)).Scan(&present); err != nil {
		t.Fatalf("count present: %v", err)
	}
	if membership != string(s.meeting.Organizer) || organizationNotice != string(current.ID) || platformNotice != "" || version != 2 || present != 1 || bruno == ana {
		t.Fatalf("stored membership %s, organization notice %s, platform notice %s, version %d, present %d", membership, organizationNotice, platformNotice, version, present)
	}
	if got := s.status(ctx, t); got != meetings.StatusRecording {
		t.Fatalf("status %s, want recording", got)
	}
}

func TestIntegrationTheConfirmationReferencesThePlatformNoticeWhenTheOrganizationHasNone(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	publishPlatform(ctx, t, s.store, s.first, "Default 1")
	current := publishPlatform(ctx, t, s.store, s.first, "Default 2")

	confirmed, err := s.store.StartRecording(ctx, s.recording(current.ID))
	var organizationNotice, platformNotice string
	var membership string
	var version int
	at := storeNow()
	readErr := s.database.owner.QueryRow(ctx, selectConfirmation, string(s.meeting.ID)).Scan(&membership, &organizationNotice, &platformNotice, &version, &at)

	if err != nil || readErr != nil || confirmed.NoticeSource != meetings.NoticeSourcePlatform || platformNotice != string(current.ID) ||
		organizationNotice != "" || version != 2 {
		t.Fatalf("confirmed %+v (%v), stored %s/%s v%d (%v)", confirmed, err, organizationNotice, platformNotice, version, readErr)
	}
}

func TestIntegrationAStartThatCannotBeConfirmedLeavesTheMeetingScheduledWithNoConfirmation(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	stale := publishOrganization(ctx, t, s.store, s.first, "Own 1")
	current := publishOrganization(ctx, t, s.store, s.first, "Own 2")
	elsewhere := meetings.MeetingID(uuid.NewString())
	cases := map[string]struct {
		start meetings.NewRecording
		want  error
	}{
		"a notice that is no longer in effect": {s.recording(stale.ID), meetings.ErrNoticeSuperseded},
		"an unknown notice":                    {s.recording(meetings.NoticeID(uuid.NewString())), meetings.ErrNoticeSuperseded},
		"someone who is not a participant":     {s.recording(current.ID, meetings.ParticipantID(uuid.NewString())), meetings.ErrPresentUnknown},
		"a meeting that does not exist":        {meetings.NewRecording{ID: uuid.NewString(), Organization: s.meeting.Organization, Meeting: elsewhere, Membership: s.meeting.Organizer, Notice: stale.ID, ConfirmedAt: storeNow()}, meetings.ErrMeetingNotFound},
	}

	for name, c := range cases {
		if _, err := s.store.StartRecording(ctx, c.start); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
	if got := s.status(ctx, t); got != meetings.StatusScheduled || s.confirmations(ctx, t) != 0 {
		t.Fatalf("status %s, confirmations %d, want nothing changed", got, s.confirmations(ctx, t))
	}
}

func TestIntegrationWithNoNoticeInEffectRecordingDoesNotStart(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)

	_, err := s.store.StartRecording(ctx, s.recording(meetings.NoticeID(uuid.NewString())))

	if !errors.Is(err, meetings.ErrNoticeNotFound) || s.status(ctx, t) != meetings.StatusScheduled {
		t.Fatalf("error %v, status %s", err, s.status(ctx, t))
	}
}

func TestIntegrationAParticipantOfAnotherMeetingIsNotPresent(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	notice := publishOrganization(ctx, t, s.store, s.first, "Own")
	other := newMeetingFor(s.first)
	if _, err := s.store.CreateMeeting(ctx, other); err != nil {
		t.Fatalf("create: %v", err)
	}
	added, err := s.store.AddParticipant(ctx, other.Organization, other.ID, meetings.Participant{Name: "Ana"}, storeNow(), auditChange(s))
	if err != nil {
		t.Fatalf("add: %v", err)
	}

	_, startErr := s.store.StartRecording(ctx, s.recording(notice.ID, added.ID))

	if !errors.Is(startErr, meetings.ErrPresentUnknown) {
		t.Fatalf("error %v, want ErrPresentUnknown", startErr)
	}
}

func TestIntegrationAMeetingStartsOnceEvenWhenStartedAtTheSameTime(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	notice := publishOrganization(ctx, t, s.store, s.first, "Own")
	const attempts = 8
	var wait sync.WaitGroup
	errs := make([]error, attempts)
	for i := range errs {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, errs[i] = s.store.StartRecording(ctx, s.recording(notice.ID))
		}()
	}
	wait.Wait()

	succeeded := 0
	for _, err := range errs {
		switch {
		case err == nil:
			succeeded++
		case !errors.Is(err, meetings.ErrMeetingNotScheduled):
			t.Errorf("unexpected error %v", err)
		}
	}
	if succeeded != 1 || s.confirmations(ctx, t) != 1 {
		t.Fatalf("%d starts succeeded and %d confirmations were stored, want one of each", succeeded, s.confirmations(ctx, t))
	}
}

func TestIntegrationOnlyTheMeetingOrganizerConfirms(t *testing.T) {
	ctx := context.Background()
	s := newParticipantSetting(ctx, t)
	notice := publishOrganization(ctx, t, s.store, s.first, "Own")
	start := s.recording(notice.ID)
	start.Membership = s.colleague(ctx, t, "active")

	_, err := s.store.StartRecording(ctx, start)

	if !errors.Is(err, meetings.ErrStartDenied) || s.status(ctx, t) != meetings.StatusScheduled || s.confirmations(ctx, t) != 0 {
		t.Fatalf("error %v, status %s", err, s.status(ctx, t))
	}
}

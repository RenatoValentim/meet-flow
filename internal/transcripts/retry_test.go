package transcripts_test

import (
	"context"
	"crypto/rand"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

type fakeRetries struct {
	store  *fakeStore
	stored []transcripts.NewRetry
	err    error
}

func (f *fakeRetries) RetryTranscript(_ context.Context, retry transcripts.NewRetry) (bool, error) {
	f.stored = append(f.stored, retry)
	f.store.stored.Status = transcripts.StatusInProgress
	return f.err == nil, f.err
}

type retrySetting struct {
	meetings fakeMeetings
	store    *fakeStore
	retries  *fakeRetries
	service  *transcripts.Service
}

func newRetrySetting(status transcripts.Status, retried ...time.Duration) retrySetting {
	s := retrySetting{
		meetings: fakeMeetings{mayEdit: true, meeting: meetings.Meeting{ID: "meeting", Organization: organization, AudioState: meetings.AudioAvailable}},
		store:    &fakeStore{stored: transcripts.StoredTranscript{Status: status}},
	}
	for _, ago := range retried {
		s.store.stored.RetriedAt = append(s.store.stored.RetriedAt, fakeClock{}.Now().Add(-ago))
	}
	s.retries = &fakeRetries{store: s.store}
	s.service = transcripts.NewService(transcripts.Dependencies{
		Clock: fakeClock{}, Randomness: rand.Reader, Meetings: s.meetings, Speech: &fakeSpeech{}, Store: s.store, Retries: s.retries, Sealer: fakeSealer{},
	})
	return s
}

func (s retrySetting) retry() (transcripts.Transcript, error) {
	return s.service.Retry(context.Background(), organizations.Member{User: "editor"}, organization, "meeting")
}

func (s retrySetting) offered(t *testing.T) transcripts.RetryOffer {
	t.Helper()
	read, err := s.service.Read(context.Background(), organizations.Member{}, organization, "meeting")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return read.Retry
}

func TestComponentAnEditorPutsAFailedTranscriptBackInProgressWithAnAuditRecord(t *testing.T) {
	s := newRetrySetting(transcripts.StatusFailed)
	now := fakeClock{}.Now()

	read, err := s.retry()

	if err != nil || read.Status != transcripts.StatusInProgress || len(s.retries.stored) != 1 {
		t.Fatalf("read %+v (%v), stored %+v", read, err, s.retries.stored)
	}
	got := s.retries.stored[0]
	if got.Record.ID == "" {
		t.Error("the Audit Record has no identifier")
	}
	got.Record.ID = ""
	want := transcripts.NewRetry{
		Waiting: transcripts.Waiting{Organization: organization, Meeting: "meeting"}, At: now, Since: now.Add(-24 * time.Hour), Limit: 3,
		Record: audit.Record{Actor: "editor", Action: audit.ActionTranscriptRetried, OrganizationID: "organization", OccurredAt: now, MeetingID: "meeting"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("stored %+v, want %+v", got, want)
	}
}

func TestComponentATranscriptThatIsNotFailedIsReturnedUnchangedByARetry(t *testing.T) {
	for _, status := range []transcripts.Status{transcripts.StatusUnavailable, transcripts.StatusInProgress, transcripts.StatusReady} {
		s := newRetrySetting(status)

		if read, err := s.retry(); err != nil || read.Status != status || len(s.retries.stored) != 0 {
			t.Errorf("%s: read %+v (%v), stored %+v", status, read, err, s.retries.stored)
		}
	}
}

func TestComponentARetryIsRefusedToWhoMayNotEditAndWithoutAudioOrService(t *testing.T) {
	reader, expired, discarded, off := newRetrySetting(transcripts.StatusFailed), newRetrySetting(transcripts.StatusFailed),
		newRetrySetting(transcripts.StatusFailed), newRetrySetting(transcripts.StatusFailed)
	reader.meetings.mayEdit = false
	expired.meetings.meeting.AudioState = meetings.AudioExpired
	discarded.meetings.meeting.AudioState = meetings.AudioDiscarded
	off.service.Speech = nil
	for _, c := range []struct {
		s    retrySetting
		want error
	}{
		{reader, meetings.ErrEditDenied}, {expired, meetings.ErrAudioExpired}, {discarded, meetings.ErrAudioDiscarded}, {off, transcripts.ErrTranscriptionOff},
	} {
		c.s.service.Meetings = c.s.meetings

		_, err := c.s.retry()

		if !errors.Is(err, c.want) || len(c.s.retries.stored) != 0 {
			t.Errorf("error %v, want %v", err, c.want)
		}
		if offer := c.s.offered(t); offer != (transcripts.RetryOffer{}) {
			t.Errorf("%v: offered %+v", c.want, offer)
		}
	}
}

func TestComponentTheFourthRetryInADayWaitsUntilTheFirstIsADayOld(t *testing.T) {
	for name, c := range map[string]struct {
		retried []time.Duration
		wait    time.Duration
	}{
		"never":              {nil, 0},
		"twice":              {[]time.Duration{time.Hour, 2 * time.Hour}, 0},
		"three today":        {[]time.Duration{time.Hour, 20 * time.Hour, 2 * time.Hour}, 4 * time.Hour},
		"one a day ago":      {[]time.Duration{24 * time.Hour, time.Hour, 2 * time.Hour}, 0},
		"many, three of now": {[]time.Duration{90 * time.Hour, 3 * time.Hour, 80 * time.Hour, 2 * time.Hour, time.Hour}, 21 * time.Hour},
	} {
		s := newRetrySetting(transcripts.StatusFailed, c.retried...)
		offer := s.offered(t)

		_, err := s.retry()

		if c.wait == 0 {
			if err != nil || len(s.retries.stored) != 1 || offer != (transcripts.RetryOffer{Allowed: true}) {
				t.Errorf("%s: %v, offered %+v", name, err, offer)
			}
			continue
		}
		var limit transcripts.RetryLimitError
		if !errors.As(err, &limit) || limit.Wait != c.wait || len(s.retries.stored) != 0 || offer.Allowed || !offer.From.Equal(fakeClock{}.Now().Add(c.wait)) {
			t.Errorf("%s: %v, offered %+v, want a wait of %v", name, err, offer, c.wait)
		}
	}
}

func TestComponentAFailureToReadOrStoreARetryIsReturned(t *testing.T) {
	broken := errors.New("database down")
	unread, unfound, unstored := newRetrySetting(transcripts.StatusFailed), newRetrySetting(transcripts.StatusFailed), newRetrySetting(transcripts.StatusFailed)
	unread.service.Meetings = fakeMeetings{err: meetings.ErrMeetingNotFound}
	unfound.store.err = broken
	unstored.retries.err = broken
	for _, c := range []struct {
		s    retrySetting
		want error
	}{{unread, meetings.ErrMeetingNotFound}, {unfound, broken}, {unstored, broken}} {
		if _, err := c.s.retry(); !errors.Is(err, c.want) {
			t.Errorf("error %v, want %v", err, c.want)
		}
	}
}

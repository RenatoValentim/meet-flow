package transcripts_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

type fakeMeetings struct {
	meeting meetings.Meeting
	mayEdit bool
	err     error
}

func (f fakeMeetings) ReadWithEditRight(context.Context, organizations.Member, organizations.ID, string) (meetings.Meeting, bool, error) {
	return f.meeting, f.mayEdit, f.err
}

type fakeStore struct {
	stored transcripts.StoredTranscript
	err    error
	asked  []meetings.MeetingID
}

func (f *fakeStore) FindTranscript(_ context.Context, _ organizations.ID, meeting meetings.MeetingID) (transcripts.StoredTranscript, error) {
	f.asked = append(f.asked, meeting)
	return f.stored, f.err
}

func readWith(reader fakeMeetings, store *fakeStore) (transcripts.Transcript, error) {
	service := transcripts.NewService(transcripts.Dependencies{Meetings: reader, Store: store, Sealer: fakeSealer{}})
	return service.Read(context.Background(), organizations.Member{}, organization, "meeting")
}

func sealed(position byte, start, end time.Duration, text string) transcripts.SealedTurn {
	return transcripts.SealedTurn{
		Turn: transcripts.Turn{Number: int(position - '0'), Start: start, End: end, Voice: 1}, SealedText: []byte("organization/meeting/turn/" + string(position) + "|" + text),
	}
}

func TestComponentAReadyTranscriptIsReadWithItsGapsInTheirPlace(t *testing.T) {
	recorded := meetings.Meeting{ID: "meeting", Recording: &meetings.RecordingSummary{Gaps: []meetings.Span{{Start: 10 * time.Second, End: 20 * time.Second}}}}
	store := &fakeStore{stored: transcripts.StoredTranscript{
		Status: transcripts.StatusReady, VoicesNeedChecking: true,
		Turns: []transcripts.SealedTurn{sealed('1', 0, 10*time.Second, "antes"), sealed('2', 20*time.Second, 25*time.Second, "depois")},
	}}

	read, err := readWith(fakeMeetings{meeting: recorded}, store)

	want := transcripts.Transcript{Status: transcripts.StatusReady, VoicesNeedChecking: true, Entries: []transcripts.Entry{
		{Turn: &transcripts.Turn{Number: 1, End: 10 * time.Second, Voice: 1, Text: "antes"}},
		{Gap: &meetings.Span{Start: 10 * time.Second, End: 20 * time.Second}},
		{Turn: &transcripts.Turn{Number: 2, Start: 20 * time.Second, End: 25 * time.Second, Voice: 1, Text: "depois"}},
	}, Voices: []transcripts.IdentifiedVoice{{Voice: 1}}}
	if err != nil || !reflect.DeepEqual(read, want) {
		t.Fatalf("read %+v (%v)", read, err)
	}
}

func TestComponentATranscriptThatIsNotReadyShowsOnlyItsStatus(t *testing.T) {
	for _, status := range []transcripts.Status{transcripts.StatusUnavailable, transcripts.StatusInProgress, transcripts.StatusFailed} {
		recorded := meetings.Meeting{ID: "meeting", Recording: &meetings.RecordingSummary{Gaps: []meetings.Span{{End: time.Minute}}}}

		read, err := readWith(fakeMeetings{meeting: recorded}, &fakeStore{stored: transcripts.StoredTranscript{Status: status}})

		if err != nil || !reflect.DeepEqual(read, transcripts.Transcript{Status: status}) {
			t.Errorf("%s: %+v (%v)", status, read, err)
		}
	}
}

func TestComponentWhoeverMayNotReadTheMeetingNeverReachesItsTranscript(t *testing.T) {
	store := &fakeStore{}

	_, err := readWith(fakeMeetings{err: meetings.ErrMeetingNotFound}, store)

	if !errors.Is(err, meetings.ErrMeetingNotFound) || len(store.asked) != 0 {
		t.Fatalf("error %v, store asked for %v", err, store.asked)
	}
}

func TestComponentATurnMovedToAnotherPlaceOrMeetingIsNeverShown(t *testing.T) {
	store := &fakeStore{stored: transcripts.StoredTranscript{Status: transcripts.StatusReady, Turns: []transcripts.SealedTurn{{Turn: transcripts.Turn{Number: 1, End: 1, Voice: 1}, SealedText: []byte("organization/meeting/turn/2|outro lugar")}}}}

	read, err := readWith(fakeMeetings{meeting: meetings.Meeting{ID: "meeting"}}, store)

	if err == nil || len(read.Entries) != 0 || !strings.Contains(err.Error(), "turn 1:") {
		t.Fatalf("read %+v (%v)", read, err)
	}
}

func TestComponentAStoreFailureIsReturned(t *testing.T) {
	store := &fakeStore{err: errors.New("database down")}

	if _, err := readWith(fakeMeetings{meeting: meetings.Meeting{ID: "meeting"}}, store); !errors.Is(err, store.err) {
		t.Fatalf("error %v", err)
	}
}

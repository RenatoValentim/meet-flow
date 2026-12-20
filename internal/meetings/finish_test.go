package meetings_test

import (
	"context"
	"crypto/rand"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

type fakeFinishing struct {
	finished []meetings.NewFinish
	timeline meetings.Timeline
	store    *fakeStore
	err      error
}

func (f *fakeFinishing) FinishRecording(_ context.Context, finish meetings.NewFinish) (meetings.Meeting, error) {
	if f.err != nil {
		return meetings.Meeting{}, f.err
	}
	f.finished = append(f.finished, finish)
	finished := f.store.stored[finish.Meeting]
	finished.Status = meetings.StatusUploading
	f.store.stored[finish.Meeting] = finished
	return finished, nil
}

func (f *fakeFinishing) RecordingTimeline(context.Context, organizations.ID, meetings.MeetingID) (meetings.Timeline, error) {
	return f.timeline, nil
}

func newFinishService(actors fakeActors, status meetings.Status) (*meetings.Service, *fakeFinishing, meetings.Meeting) {
	store, stored := storedMeeting("organizer")
	stored.Status = status
	store.stored[stored.ID] = stored
	finishing := &fakeFinishing{store: store}
	service := meetings.NewService(meetings.Dependencies{
		Clock: fakeClock{}, Randomness: rand.Reader, Actors: actors, Store: store, Roster: store, Recording: store, Finishing: finishing,
	})
	return service, finishing, stored
}

func oneSegment() meetings.FinishInput {
	return meetings.FinishInput{Segments: []meetings.SegmentDeclaration{{Segment: 1, Chunks: 3, End: 15 * time.Second}}}
}

func TestComponentTheOrganizerFinishesARecordingAndTheStoreGetsWhatWasDeclaredAndAnAuditRecordWithIdentifiersOnly(t *testing.T) {
	service, finishing, stored := newFinishService(organizerIn(directory.RoleCollaborator), meetings.StatusRecording)
	input := meetings.FinishInput{Segments: []meetings.SegmentDeclaration{
		{Segment: 2, Chunks: 1, End: 50 * time.Second}, {Segment: 1, Chunks: 3, End: 15 * time.Second},
	}}

	finished, err := service.Finish(context.Background(), actingMember(), organization, string(stored.ID), input)

	if err != nil || finished.Status != meetings.StatusUploading || len(finishing.finished) != 1 {
		t.Fatalf("finished %+v (%v), stored %d", finished, err, len(finishing.finished))
	}
	got := finishing.finished[0]
	if got.Meeting != stored.ID || got.Organization != organization || !got.At.Equal(now()) || len(got.Segments) != 2 || got.Segments[1].End != 15*time.Second {
		t.Fatalf("finish %+v", got)
	}
	if got.Record.Action != audit.ActionRecordingFinished || got.Record.MeetingID != string(stored.ID) || got.Record.Actor != actingMember().User ||
		got.Record.ID == "" || len(got.Record.ChangedFields) != 0 {
		t.Fatalf("audit record %+v", got.Record)
	}
}

func TestComponentOnlyThePlacedOrganizerOrAManagerOfTheDepartmentFinishes(t *testing.T) {
	cases := map[string]struct {
		actors fakeActors
		want   error
	}{
		"a manager of the Department":         {manager(), nil},
		"a collaborator who is not organizer": {fakeActors{actor: meetings.Actor{Membership: "other", Departments: collaborator().actor.Departments}}, meetings.ErrFinishDenied},
		"an organizer without an assignment":  {organizerIn(""), nil},
		"an organizer who only reads":         {organizerIn(directory.RoleDepartmentReader), nil},
		"a stranger":                          {fakeActors{actor: meetings.Actor{Membership: "x"}}, meetings.ErrMeetingNotFound},
	}
	wants := map[string]error{
		"an organizer without an assignment": meetings.ErrFinishDenied, "an organizer who only reads": meetings.ErrFinishDenied,
	}
	for name, c := range cases {
		service, finishing, stored := newFinishService(c.actors, meetings.StatusRecording)
		want := c.want
		if override, found := wants[name]; found {
			want = override
		}

		_, err := service.Finish(context.Background(), actingMember(), organization, string(stored.ID), oneSegment())

		requireError(t, name, err, want)
		if want != nil && len(finishing.finished) != 0 {
			t.Errorf("%s: a refused finish reached the store", name)
		}
	}
}

func TestComponentAnInvalidDeclarationIsRefusedBeforeTheStoreIsAsked(t *testing.T) {
	seg := func(segment, chunks int, end time.Duration) []meetings.SegmentDeclaration {
		return []meetings.SegmentDeclaration{{Segment: segment, Chunks: chunks, End: end}}
	}
	cases := map[string][]meetings.SegmentDeclaration{
		"segment zero":             seg(0, 1, time.Second),
		"segment past the maximum": seg(meetings.MaxSegment+1, 1, time.Second),
		"no chunks":                seg(1, 0, time.Second),
		"too many chunks":          seg(1, meetings.MaxChunkNumber+1, time.Second),
		"end at zero":              seg(1, 1, 0),
		"end past the time limit":  seg(1, 1, meetings.RecordingLimit+time.Millisecond),
		"the same segment twice":   append(seg(1, 1, time.Second), seg(1, 2, 2*time.Second)...),
	}
	for name, declared := range cases {
		service, finishing, stored := newFinishService(organizerIn(directory.RoleCollaborator), meetings.StatusRecording)

		_, err := service.Finish(context.Background(), actingMember(), organization, string(stored.ID), meetings.FinishInput{Segments: declared})

		requireError(t, name, err, meetings.ErrInvalidFinish)
		if len(finishing.finished) != 0 {
			t.Errorf("%s: reached the store", name)
		}
	}
}

func TestComponentAMeetingThatNeverStartedRecordingCannotBeFinished(t *testing.T) {
	for _, status := range []meetings.Status{meetings.StatusScheduled, meetings.StatusCancelled} {
		service, _, stored := newFinishService(organizerIn(directory.RoleCollaborator), status)

		_, err := service.Finish(context.Background(), actingMember(), organization, string(stored.ID), oneSegment())

		requireError(t, string(status), err, meetings.ErrMeetingNotFinishable)
	}
}

func TestComponentARecordedMeetingWithNoRecordedTimeIsNotComplete(t *testing.T) {
	service, _, stored := newFinishService(organizerIn(directory.RoleCollaborator), meetings.StatusRecorded)

	read, err := service.Read(context.Background(), actingMember(), organization, string(stored.ID))

	if err != nil || read.Recording == nil || read.Recording.Duration != 0 || len(read.Recording.Gaps) != 0 || read.Recording.Complete {
		t.Fatalf("read %+v (%v)", read.Recording, err)
	}
}

package meetings_test

import (
	"context"
	"crypto/rand"
	"reflect"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

type fakeAutoStops struct {
	overdue []meetings.OverdueRecording
	held    map[meetings.MeetingID][]meetings.HeldChunk
}

func (f *fakeAutoStops) OverdueRecordings(context.Context, time.Time) ([]meetings.OverdueRecording, error) {
	return f.overdue, nil
}

func (f *fakeAutoStops) RecordingToStop(_ context.Context, _ organizations.ID, meeting meetings.MeetingID) (meetings.StoppingRecording, error) {
	return meetings.StoppingRecording{Organizer: "organizer", Chunks: f.held[meeting]}, nil
}

type recordingFinisher struct {
	finished []meetings.NewFinish
}

func (f *recordingFinisher) FinishRecording(_ context.Context, finish meetings.NewFinish) (meetings.Meeting, error) {
	f.finished = append(f.finished, finish)
	return meetings.Meeting{}, nil
}

func (f *recordingFinisher) RecordingTimeline(context.Context, organizations.ID, meetings.MeetingID) (meetings.Timeline, error) {
	return meetings.Timeline{}, nil
}

func stopOverdueWith(t *testing.T, held map[meetings.MeetingID][]meetings.HeldChunk) (int, []meetings.NewFinish) {
	t.Helper()
	stops := &fakeAutoStops{held: held}
	for id := range held {
		stops.overdue = append(stops.overdue, meetings.OverdueRecording{Organization: "org", Meeting: id})
	}
	finisher := &recordingFinisher{}
	service := meetings.NewService(meetings.Dependencies{Clock: fakeClock{}, Randomness: rand.Reader, AutoStops: stops, Finishing: finisher})

	stopped, err := service.StopOverdue(context.Background())

	if err != nil {
		t.Fatalf("stop overdue: %v", err)
	}
	return stopped, finisher.finished
}

func declaredFor(t *testing.T, chunks ...meetings.HeldChunk) []meetings.SegmentDeclaration {
	t.Helper()
	_, finished := stopOverdueWith(t, map[meetings.MeetingID][]meetings.HeldChunk{"meeting": chunks})
	if len(finished) != 1 {
		t.Fatalf("finished %d recordings", len(finished))
	}
	return finished[0].Segments
}

func chunkAt(segment, number int, offset time.Duration) meetings.HeldChunk {
	return meetings.HeldChunk{Segment: segment, Number: number, Offset: offset}
}

func TestComponentStoppingOverdueRecordingsReturnsHowManyItStopped(t *testing.T) {
	stopped, finished := stopOverdueWith(t, map[meetings.MeetingID][]meetings.HeldChunk{"a": nil, "b": nil, "c": nil})

	if stopped != 3 || len(finished) != 3 {
		t.Fatalf("stopped %d, finished %d", stopped, len(finished))
	}
}

func TestComponentASegmentEndsWhereTheSmallestSpacingBetweenItsChunksPutsTheLastChunkEnd(t *testing.T) {
	declared := declaredFor(t, chunkAt(1, 1, 0), chunkAt(1, 2, 5*time.Second), chunkAt(1, 3, 7*time.Second))

	want := []meetings.SegmentDeclaration{{Segment: 1, Chunks: 3, End: 9 * time.Second}}
	if !reflect.DeepEqual(declared, want) {
		t.Fatalf("declared %+v, want %+v", declared, want)
	}
}

func TestComponentChunksAtTheSameOffsetDoNotChangeTheSpacingLearnedSoFar(t *testing.T) {
	declared := declaredFor(t, chunkAt(1, 1, 0), chunkAt(1, 2, 5*time.Second), chunkAt(1, 3, 5*time.Second))

	want := []meetings.SegmentDeclaration{{Segment: 1, Chunks: 3, End: 10 * time.Second}}
	if !reflect.DeepEqual(declared, want) {
		t.Fatalf("declared %+v, want %+v", declared, want)
	}
}

func TestComponentASegmentWithASingleChunkEndsOneMillisecondAfterIt(t *testing.T) {
	declared := declaredFor(t, chunkAt(1, 1, 5*time.Second), chunkAt(2, 1, 8*time.Second), chunkAt(2, 2, 11*time.Second))

	want := []meetings.SegmentDeclaration{
		{Segment: 1, Chunks: 1, End: 5*time.Second + time.Millisecond}, {Segment: 2, Chunks: 2, End: 14 * time.Second},
	}
	if !reflect.DeepEqual(declared, want) {
		t.Fatalf("declared %+v, want %+v", declared, want)
	}
}

func TestComponentASegmentRecordsTheChunkNumbersTheServerNeverGotAndSpacesTheEndByTheirCount(t *testing.T) {
	declared := declaredFor(t, chunkAt(1, 2, 5*time.Second), chunkAt(1, 3, 10*time.Second), chunkAt(1, 6, 25*time.Second))

	want := []meetings.SegmentDeclaration{{Segment: 1, Chunks: 6, End: 30 * time.Second, Missing: []int{1, 4, 5}}}
	if !reflect.DeepEqual(declared, want) {
		t.Fatalf("declared %+v, want %+v", declared, want)
	}
}

func TestComponentTheSpacingIsLearnedFromAHoleWhenNoTwoChunksAreConsecutive(t *testing.T) {
	declared := declaredFor(t, chunkAt(1, 1, 0), chunkAt(1, 3, 10*time.Second))

	want := []meetings.SegmentDeclaration{{Segment: 1, Chunks: 3, End: 15 * time.Second, Missing: []int{2}}}
	if !reflect.DeepEqual(declared, want) {
		t.Fatalf("declared %+v, want %+v", declared, want)
	}
}

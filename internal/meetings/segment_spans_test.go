package meetings_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func TestComponentASegmentWithoutHolesIsOneSpanFromItsFirstChunkHeldToItsEnd(t *testing.T) {
	declaration := meetings.SegmentDeclaration{Segment: 1, Chunks: 3, End: 20 * time.Second}

	got := meetings.SegmentSpans(declaration, []meetings.HeldChunk{chunkAt(1, 1, 2*time.Second), chunkAt(1, 2, 7*time.Second)})

	want := []meetings.Span{{Start: 2 * time.Second, End: 20 * time.Second}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("spans %+v, want %+v", got, want)
	}
}

func TestComponentASegmentIsSplitAtEveryChunkItWillNeverGet(t *testing.T) {
	declaration := meetings.SegmentDeclaration{Segment: 1, Chunks: 6, End: 30 * time.Second, Missing: []int{3, 4}}
	held := []meetings.HeldChunk{
		chunkAt(1, 1, 0), chunkAt(1, 2, 5*time.Second), chunkAt(1, 5, 20*time.Second), chunkAt(1, 6, 25*time.Second),
	}

	got := meetings.SegmentSpans(declaration, held)

	want := []meetings.Span{{Start: 0, End: 10 * time.Second}, {Start: 20 * time.Second, End: 30 * time.Second}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("spans %+v, want %+v", got, want)
	}
}

func TestComponentAChunkHeldDespiteBeingListedAsMissingLeavesNoHole(t *testing.T) {
	declaration := meetings.SegmentDeclaration{Segment: 1, Chunks: 3, End: 15 * time.Second, Missing: []int{2}}
	held := []meetings.HeldChunk{chunkAt(1, 1, 0), chunkAt(1, 2, 5*time.Second), chunkAt(1, 3, 10*time.Second)}

	got := meetings.SegmentSpans(declaration, held)

	want := []meetings.Span{{Start: 0, End: 15 * time.Second}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("spans %+v, want %+v", got, want)
	}
}

func TestComponentASegmentWithNoChunkHeldHasNoSpan(t *testing.T) {
	declaration := meetings.SegmentDeclaration{Segment: 1, Chunks: 2, End: 10 * time.Second}

	if got := meetings.SegmentSpans(declaration, nil); len(got) != 0 {
		t.Fatalf("spans %+v, want none", got)
	}
}

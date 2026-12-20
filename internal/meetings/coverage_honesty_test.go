package meetings_test

import (
	"reflect"
	"testing"
	"testing/quick"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func TestComponentACaptureThatDiesBeforeTheFinishLeavesTheRestOfTheRecordingAsAGap(t *testing.T) {
	coverage := meetings.CoverageOf([]meetings.Span{span(0, 600)}, nil, 1800*time.Second)

	if !reflect.DeepEqual(coverage.Gaps, []meetings.Span{span(600, 1800)}) || coverage.Duration != 600*time.Second {
		t.Fatalf("coverage %+v", coverage)
	}
}

func TestComponentTimeBeforeTheFirstSegmentIsAGap(t *testing.T) {
	coverage := meetings.CoverageOf([]meetings.Span{span(30, 60)}, nil, 60*time.Second)

	if !reflect.DeepEqual(coverage.Gaps, []meetings.Span{span(0, 30)}) {
		t.Fatalf("gaps %+v", coverage.Gaps)
	}
}

func TestComponentThePauseOpenAtTheFinishExcusesTheTimeAfterTheLastSegment(t *testing.T) {
	coverage := meetings.CoverageOf([]meetings.Span{span(0, 60)}, []meetings.Span{span(60, 100)}, 100*time.Second)

	if len(coverage.Gaps) != 0 {
		t.Fatalf("gaps %+v", coverage.Gaps)
	}
}

func TestComponentTheStartAndTheEndOfARecordingFollowTheSameToleranceAsTheMiddle(t *testing.T) {
	coverage := meetings.CoverageOf([]meetings.Span{{Start: time.Second, End: 60 * time.Second}}, nil, 61*time.Second)

	if len(coverage.Gaps) != 0 {
		t.Fatalf("gaps %+v", coverage.Gaps)
	}
}

func TestComponentAPauseAndResumeTimedByTheServerClockLeaveNoGapWhenTheyDifferFromTheSegmentsByLessThanTheTolerance(t *testing.T) {
	segments := []meetings.Span{span(0, 60), span(100, 160)}
	pauses := []meetings.Span{{Start: 60*time.Second + 500*time.Millisecond, End: 99 * time.Second}}

	coverage := meetings.CoverageOf(segments, pauses, 160*time.Second)

	if len(coverage.Gaps) != 0 {
		t.Fatalf("gaps %+v", coverage.Gaps)
	}
}

func TestComponentATimeAsLongAsTheToleranceIsAGapAndAShorterOneIsNot(t *testing.T) {
	short := meetings.CoverageOf([]meetings.Span{span(0, 60), span(60+1, 100)}, nil, 100*time.Second)
	atTolerance := meetings.CoverageOf([]meetings.Span{span(0, 60), span(62, 100)}, nil, 100*time.Second)

	if len(short.Gaps) != 0 || !reflect.DeepEqual(atTolerance.Gaps, []meetings.Span{span(60, 62)}) {
		t.Fatalf("short %+v, at the tolerance %+v", short.Gaps, atTolerance.Gaps)
	}
	if meetings.GapTolerance != 2*time.Second {
		t.Fatalf("tolerance %v", meetings.GapTolerance)
	}
}

type holeLayout struct {
	Hole  uint16
	Pause [2]uint16
}

func TestComponentNoGapIsShorterThanTheToleranceWhateverTheSpansAre(t *testing.T) {
	property := func(l holeLayout) bool {
		hole := time.Duration(l.Hole) * time.Millisecond % (2 * meetings.GapTolerance)
		segments := []meetings.Span{span(0, 60), {Start: 60*time.Second + hole, End: 200 * time.Second}}
		pauseStart := 60*time.Second + time.Duration(l.Pause[0])*time.Millisecond
		pauses := []meetings.Span{{Start: pauseStart, End: pauseStart + time.Duration(l.Pause[1])*time.Millisecond}}
		for _, gap := range meetings.CoverageOf(segments, pauses, 200*time.Second).Gaps {
			if gap.End-gap.Start < meetings.GapTolerance {
				return false
			}
		}
		return true
	}
	if err := quick.Check(property, &quick.Config{MaxCount: 3000}); err != nil {
		t.Fatal(err)
	}
}

func TestComponentAnEmptySegmentOrPauseDoesNotSplitAGap(t *testing.T) {
	emptySegment := meetings.CoverageOf([]meetings.Span{span(0, 10), span(20, 20), span(30, 40)}, nil, 40*time.Second)
	emptyPause := meetings.CoverageOf([]meetings.Span{span(0, 10), span(30, 40)}, []meetings.Span{span(20, 20)}, 40*time.Second)

	want := []meetings.Span{span(10, 30)}
	if !reflect.DeepEqual(emptySegment.Gaps, want) || !reflect.DeepEqual(emptyPause.Gaps, want) {
		t.Fatalf("with an empty segment %+v, with an empty pause %+v, want %+v", emptySegment.Gaps, emptyPause.Gaps, want)
	}
}

func TestComponentOverlappingPausesAndSegmentsInsideOthersExcuseAndCountTimeOnce(t *testing.T) {
	segments := []meetings.Span{span(0, 100), span(10, 20), span(90, 110)}
	pauses := []meetings.Span{span(120, 150), span(130, 140), span(140, 170)}

	coverage := meetings.CoverageOf(segments, pauses, 200*time.Second)

	if coverage.Duration != 110*time.Second || !reflect.DeepEqual(coverage.Gaps, []meetings.Span{span(110, 120), span(170, 200)}) {
		t.Fatalf("coverage %+v", coverage)
	}
}

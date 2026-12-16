package meetings_test

import (
	"reflect"
	"testing"
	"testing/quick"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

func span(start, end int) meetings.Span {
	return meetings.Span{Start: time.Duration(start) * time.Second, End: time.Duration(end) * time.Second}
}

func TestComponentTheTimeBetweenSegmentsThatIsNotAPauseIsAGap(t *testing.T) {
	segments := []meetings.Span{span(0, 60), span(100, 160), span(200, 230)}
	pauses := []meetings.Span{span(60, 100)}

	coverage := meetings.CoverageOf(segments, pauses, 230*time.Second)

	if !reflect.DeepEqual(coverage.Gaps, []meetings.Span{span(160, 200)}) || coverage.Duration != 150*time.Second {
		t.Fatalf("coverage %+v", coverage)
	}
}

func TestComponentASegmentThatFollowsAPauseAfterAWhileLeavesTheTimeOutsideThePauseAsGaps(t *testing.T) {
	segments := []meetings.Span{span(0, 60), span(100, 160)}
	pauses := []meetings.Span{span(70, 90)}

	coverage := meetings.CoverageOf(segments, pauses, 160*time.Second)

	if !reflect.DeepEqual(coverage.Gaps, []meetings.Span{span(60, 70), span(90, 100)}) {
		t.Fatalf("gaps %+v", coverage.Gaps)
	}
}

func TestComponentSegmentsThatTouchOrOverlapLeaveNoGapAndCountTheirTimeOnce(t *testing.T) {
	coverage := meetings.CoverageOf([]meetings.Span{span(50, 120), span(0, 50), span(100, 130)}, nil, 130*time.Second)

	if len(coverage.Gaps) != 0 || coverage.Duration != 130*time.Second {
		t.Fatalf("coverage %+v", coverage)
	}
}

func TestComponentAnUnorderedPauseListGivesTheSameGaps(t *testing.T) {
	segments := []meetings.Span{span(0, 10), span(100, 110)}
	pauses := []meetings.Span{span(60, 80), span(20, 40)}

	coverage := meetings.CoverageOf(segments, pauses, 110*time.Second)

	want := []meetings.Span{span(10, 20), span(40, 60), span(80, 100)}
	if !reflect.DeepEqual(coverage.Gaps, want) {
		t.Fatalf("gaps %+v, want %+v", coverage.Gaps, want)
	}
}

func TestComponentARecordingWithNoSegmentsHasNoDurationAndEveryMomentOutsideThePausesIsAGap(t *testing.T) {
	coverage := meetings.CoverageOf(nil, []meetings.Span{span(0, 10)}, 100*time.Second)

	if !reflect.DeepEqual(coverage.Gaps, []meetings.Span{span(10, 100)}) || coverage.Duration != 0 {
		t.Fatalf("coverage %+v", coverage)
	}
}

const (
	pointsInRecording = 120
	pointSize         = 10 * time.Second
)

type layout struct {
	Segments [4][2]uint8
	Pauses   [3][2]uint8
	End      uint8
}

func (l layout) end() time.Duration {
	return time.Duration(int(l.End)%pointsInRecording) * pointSize
}

func (l layout) spans() (segments, pauses []meetings.Span) {
	return spansOf(l.Segments[:]), spansOf(l.Pauses[:])
}

func spansOf(pairs [][2]uint8) []meetings.Span {
	var spans []meetings.Span
	for _, pair := range pairs {
		start, end := int(pair[0])%pointsInRecording, int(pair[1])%pointsInRecording
		if start > end {
			start, end = end, start
		}
		if start < end {
			spans = append(spans, meetings.Span{Start: time.Duration(start) * pointSize, End: time.Duration(end) * pointSize})
		}
	}
	return spans
}

func covers(spans []meetings.Span, point int) bool {
	at := time.Duration(point) * pointSize
	for _, s := range spans {
		if s.Start <= at && at < s.End {
			return true
		}
	}
	return false
}

func hullOf(spans []meetings.Span) (first, last int) {
	first, last = pointsInRecording, 0
	for _, s := range spans {
		first = min(first, int(s.Start/pointSize))
		last = max(last, int(s.End/pointSize))
	}
	return first, last
}

func checkLayouts(t *testing.T, property func(layout) bool) {
	t.Helper()
	if err := quick.Check(property, &quick.Config{MaxCount: 3000}); err != nil {
		t.Fatal(err)
	}
}

func extentOf(l layout, segments []meetings.Span) int {
	_, last := hullOf(segments)
	return max(last, int(l.end()/pointSize))
}

func TestComponentEveryMomentOfTheRecordingIsInASegmentAPauseOrAGapAndNeverMoreThanOne(t *testing.T) {
	checkLayouts(t, func(l layout) bool {
		segments, pauses := l.spans()
		coverage := meetings.CoverageOf(segments, pauses, l.end())
		for point := range extentOf(l, segments) {
			recorded, paused, missing := covers(segments, point), covers(pauses, point), covers(coverage.Gaps, point)
			if missing != (!recorded && !paused) {
				return false
			}
		}
		return true
	})
}

func TestComponentNoGapLiesOutsideTheRecordingOrIsEmptyAndGapsAreOrderedApart(t *testing.T) {
	checkLayouts(t, func(l layout) bool {
		segments, pauses := l.spans()
		coverage := meetings.CoverageOf(segments, pauses, l.end())
		extent := extentOf(l, segments)
		var previousEnd time.Duration
		for i, gap := range coverage.Gaps {
			if gap.Start >= gap.End || gap.Start < 0 || int(gap.End/pointSize) > extent {
				return false
			}
			if i > 0 && gap.Start <= previousEnd {
				return false
			}
			previousEnd = gap.End
		}
		return true
	})
}

func TestComponentTheDurationIsTheTimeCoveredBySegmentsCountedOnce(t *testing.T) {
	checkLayouts(t, func(l layout) bool {
		segments, pauses := l.spans()
		coverage := meetings.CoverageOf(segments, pauses, l.end())
		var covered time.Duration
		for point := 0; point < pointsInRecording; point++ {
			if covers(segments, point) {
				covered += pointSize
			}
		}
		return coverage.Duration == covered
	})
}

func TestComponentAPauseThatCoversTheWholeRecordingLeavesNoGap(t *testing.T) {
	checkLayouts(t, func(l layout) bool {
		segments, _ := l.spans()
		everything := []meetings.Span{{Start: 0, End: time.Duration(extentOf(l, segments)) * pointSize}}
		return len(meetings.CoverageOf(segments, everything, l.end()).Gaps) == 0
	})
}

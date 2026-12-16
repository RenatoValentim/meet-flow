package meetings

import (
	"cmp"
	"slices"
	"time"
)

// GapTolerance is how long a stretch with no audio and no pause must be to count as a gap. Pauses are
// timed by the platform's clock and segments by the device's, so a shorter stretch around a pause is the
// difference between the two clocks and not missing audio.
const GapTolerance = 2 * time.Second

// Span is a stretch of time counted from the start of a recording. It holds Start and not End.
type Span struct {
	Start time.Duration
	End   time.Duration
}

// Coverage is what the segments of a recording hold: Duration is the time they cover, each moment
// counted once, and Gaps are the stretches between segments that no segment and no pause covers, in
// order.
type Coverage struct {
	Duration time.Duration
	Gaps     []Span
}

// CoverageOf computes the Coverage of segments, given the pauses of the recording and end, where the
// recording ended. A gap is time from the recording start to end that no segment and no pause covers, at
// least GapTolerance long: between two segments, before the first, and after the last. Only the
// platform's own record of pauses can excuse missing audio; nothing the client reports does. A recording
// with no segment is one gap from its start to end, less its pauses. Segments and pauses may come in any
// order and may overlap. Empty spans are ignored.
func CoverageOf(segments, pauses []Span, end time.Duration) Coverage {
	covered := mergedSpans(segments)
	var coverage Coverage
	excused := mergedSpans(pauses)
	var reached time.Duration
	for _, span := range covered {
		coverage.Duration += span.End - span.Start
		coverage.Gaps = append(coverage.Gaps, gapsWithin(Span{Start: reached, End: span.Start}, excused)...)
		reached = span.End
	}
	coverage.Gaps = append(coverage.Gaps, gapsWithin(Span{Start: reached, End: end}, excused)...)
	return coverage
}

func gapsWithin(hole Span, excused []Span) []Span {
	var gaps []Span
	for _, gap := range subtractSpans(hole, excused) {
		if gap.End-gap.Start >= GapTolerance {
			gaps = append(gaps, gap)
		}
	}
	return gaps
}

func mergedSpans(spans []Span) []Span {
	sorted := slices.DeleteFunc(slices.Clone(spans), func(s Span) bool { return s.End <= s.Start })
	slices.SortFunc(sorted, func(a, b Span) int { return cmp.Compare(a.Start, b.Start) })
	var merged []Span
	for _, span := range sorted {
		last := len(merged) - 1
		if last >= 0 && span.Start <= merged[last].End {
			merged[last].End = max(merged[last].End, span.End)
			continue
		}
		merged = append(merged, span)
	}
	return merged
}

func subtractSpans(whole Span, removed []Span) []Span {
	var remaining []Span
	from := whole.Start
	for _, cut := range removed {
		if cut.End <= from || cut.Start >= whole.End {
			continue
		}
		if cut.Start > from {
			remaining = append(remaining, Span{Start: from, End: cut.Start})
		}
		from = max(from, cut.End)
	}
	if from < whole.End {
		remaining = append(remaining, Span{Start: from, End: whole.End})
	}
	return remaining
}

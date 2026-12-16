package meetings

import (
	"cmp"
	"slices"
	"time"
)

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

// CoverageOf computes the Coverage of segments, given the pauses of the recording. A gap is time between
// two segments that is not a pause, so only the platform's own record of pauses can excuse missing
// audio; nothing the client reports does. Segments and pauses may come in any order and may overlap.
// Empty spans are ignored.
func CoverageOf(segments, pauses []Span) Coverage {
	covered := mergedSpans(segments)
	var coverage Coverage
	for _, span := range covered {
		coverage.Duration += span.End - span.Start
	}
	excused := mergedSpans(pauses)
	for i := 1; i < len(covered); i++ {
		between := Span{Start: covered[i-1].End, End: covered[i].Start}
		coverage.Gaps = append(coverage.Gaps, subtractSpans(between, excused)...)
	}
	return coverage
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

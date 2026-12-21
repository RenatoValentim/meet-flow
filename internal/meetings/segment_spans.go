package meetings

import (
	"cmp"
	"slices"
	"time"
)

// SegmentSpans returns the stretches of audio the platform holds for one segment, given the declaration
// of the segment and the chunks held for it: each starts at the first chunk of a run of chunks held and
// ends one spacing of the chunks after the last one, or where the declaration ends for the last run. A
// chunk the declaration lists in Missing splits the segment, so the hole it leaves is left uncovered. A
// segment with no chunk held has no span.
func SegmentSpans(declaration SegmentDeclaration, held []HeldChunk) []Span {
	chunks := slices.SortedFunc(slices.Values(held), func(a, b HeldChunk) int { return cmp.Compare(a.Number, b.Number) })
	if len(chunks) == 0 {
		return nil
	}
	spacing := chunkSpacing(chunks)
	spans := []Span{{Start: chunks[0].Offset}}
	for i := 1; i < len(chunks); i++ {
		if !holeBetween(declaration.Missing, chunks[i-1].Number, chunks[i].Number) {
			continue
		}
		spans[len(spans)-1].End = min(chunks[i-1].Offset+spacing, chunks[i].Offset)
		spans = append(spans, Span{Start: chunks[i].Offset})
	}
	spans[len(spans)-1].End = declaration.End
	return spans
}

func holeBetween(missing []int, before, after int) bool {
	return slices.ContainsFunc(missing, func(number int) bool { return number > before && number < after })
}

func chunkSpacing(chunks []HeldChunk) time.Duration {
	spacing := time.Duration(0)
	for i := 1; i < len(chunks); i++ {
		numbers := chunks[i].Number - chunks[i-1].Number
		apart := chunks[i].Offset - chunks[i-1].Offset
		if numbers > 0 && apart > 0 {
			spacing = min(cmp.Or(spacing, apart/time.Duration(numbers)), apart/time.Duration(numbers))
		}
	}
	return max(spacing, time.Millisecond)
}

package transcripts

import (
	"cmp"
	"slices"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

type speaker struct {
	segment int
	name    string
}

// arrange places speech on the timeline of the recording and names its voices in the order they are first
// heard. A speaker the service does not follow between segments is a different voice in each of them, so
// two people are never shown as one. It returns ErrMalformedSpeech for a turn of an unknown segment or
// with impossible times.
func arrange(speech Speech, segments []meetings.RecordedSegment) ([]Turn, error) {
	spoken, err := onTimeline(speech.Turns, segments)
	if err != nil {
		return nil, err
	}
	voices := map[speaker]Voice{}
	turns := make([]Turn, 0, len(spoken))
	for _, turn := range spoken {
		who := speaker{name: turn.Speaker}
		if !speech.SpeakersMatchAcrossSegments {
			who.segment = turn.Segment
		}
		if voices[who] == 0 {
			voices[who] = Voice(len(voices) + 1)
		}
		turns = append(turns, Turn{
			Start: turn.Start, End: turn.End, Voice: voices[who], Text: turn.Text,
			Overlapping: turn.Overlapping, Unintelligible: turn.Unintelligible,
		})
	}
	return turns, nil
}

func onTimeline(turns []SpokenTurn, segments []meetings.RecordedSegment) ([]SpokenTurn, error) {
	starts := make(map[int]time.Duration, len(segments))
	for _, segment := range segments {
		starts[segment.Number] = segment.Place.Start
	}
	placed := slices.Clone(turns)
	for i, turn := range placed {
		start, known := starts[turn.Segment]
		if !known || turn.Start < 0 || turn.End < turn.Start {
			return nil, ErrMalformedSpeech
		}
		placed[i].Start += start
		placed[i].End += start
	}
	slices.SortStableFunc(placed, func(a, b SpokenTurn) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.End, b.End))
	})
	return placed, nil
}

func voicesNeedChecking(speech Speech) bool {
	if speech.SpeakersMatchAcrossSegments || len(speech.Turns) == 0 {
		return false
	}
	first := speech.Turns[0].Segment
	return slices.ContainsFunc(speech.Turns, func(turn SpokenTurn) bool { return turn.Segment != first })
}

func inTimeOrder(turns []Turn, gaps []meetings.Span) []Entry {
	entries := make([]Entry, 0, len(turns)+len(gaps))
	for _, gap := range gaps {
		entries = append(entries, Entry{Gap: &gap})
	}
	for _, turn := range turns {
		entries = append(entries, Entry{Turn: &turn})
	}
	slices.SortStableFunc(entries, func(a, b Entry) int { return cmp.Compare(a.start(), b.start()) })
	return entries
}

func (e Entry) start() time.Duration {
	if e.Gap != nil {
		return e.Gap.Start
	}
	return e.Turn.Start
}

package httpapi

import (
	"context"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const (
	routeReadTranscript = "GET /organizations/{organization}/meetings/{meeting}/transcript"

	entryTurn entryKind = "turn"
	entryGap  entryKind = "gap"
)

type entryKind string

// TranscriptReader reads the Transcript of a meeting.
type TranscriptReader interface {
	Read(ctx context.Context, member organizations.Member, id organizations.ID, meeting string) (transcripts.Transcript, error)
}

type transcriptResponse struct {
	Status             string          `json:"status"`
	VoicesNeedChecking bool            `json:"voices_need_checking"`
	Entries            []entryResponse `json:"entries"`
}

type entryResponse struct {
	Kind        entryKind     `json:"kind"`
	StartMillis int64         `json:"start_ms"`
	EndMillis   int64         `json:"end_ms"`
	Turn        *turnResponse `json:"turn,omitempty"`
}

type turnResponse struct {
	Voice          string `json:"voice"`
	Text           string `json:"text"`
	Overlapping    bool   `json:"overlapping"`
	Unintelligible bool   `json:"unintelligible"`
	Segment        int    `json:"segment"`
	OffsetMillis   int64  `json:"segment_offset_ms"`
}

// WithTranscripts adds the route that reads the Transcript of a meeting. It answers 200 with status
// "unavailable", "in_progress", "ready", or "failed", and never lets the answer be cached. entries is empty
// unless the status is "ready", and holds the turns and the gaps of the recording in time order. A
// turn starts segment_offset_ms into the audio of its segment.
func WithTranscripts(reader TranscriptReader) Option {
	return func(a *api, mux *http.ServeMux) {
		a.transcripts = reader
		mux.HandleFunc(routeReadTranscript, a.readTranscript)
	}
}

func (a *api) readTranscript(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	found, err := a.transcripts.Read(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.Header().Set(cacheControlHeader, privateNoStore)
	writeJSON(w, http.StatusOK, presentTranscript(found))
}

func presentTranscript(transcript transcripts.Transcript) transcriptResponse {
	response := transcriptResponse{
		Status: string(transcript.Status), VoicesNeedChecking: transcript.VoicesNeedChecking,
		Entries: make([]entryResponse, 0, len(transcript.Entries)),
	}
	for _, entry := range transcript.Entries {
		response.Entries = append(response.Entries, presentEntry(entry))
	}
	return response
}

func presentEntry(entry transcripts.Entry) entryResponse {
	if entry.Gap != nil {
		return entryResponse{Kind: entryGap, StartMillis: entry.Gap.Start.Milliseconds(), EndMillis: entry.Gap.End.Milliseconds()}
	}
	turn := entry.Turn
	return entryResponse{
		Kind: entryTurn, StartMillis: turn.Start.Milliseconds(), EndMillis: turn.End.Milliseconds(),
		Turn: &turnResponse{
			Voice: turn.Voice.Label(), Text: turn.Text, Overlapping: turn.Overlapping, Unintelligible: turn.Unintelligible,
			Segment: turn.Audio.Segment, OffsetMillis: turn.Audio.Offset.Milliseconds(),
		},
	}
}

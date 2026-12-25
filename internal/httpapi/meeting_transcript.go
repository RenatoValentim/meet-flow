package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const (
	routeReadTranscript  = "GET /organizations/{organization}/meetings/{meeting}/transcript"
	routeRetryTranscript = "POST /organizations/{organization}/meetings/{meeting}/transcript/retry"

	entryTurn entryKind = "turn"
	entryGap  entryKind = "gap"
)

type entryKind string

// Transcripts reads the Transcript of a meeting and retries a failed one.
type Transcripts interface {
	Read(ctx context.Context, member organizations.Member, id organizations.ID, meeting string) (transcripts.Transcript, error)
	Retry(ctx context.Context, member organizations.Member, id organizations.ID, meeting string) (transcripts.Transcript, error)
}

type transcriptResponse struct {
	Status             string          `json:"status"`
	VoicesNeedChecking bool            `json:"voices_need_checking"`
	CanRetry           bool            `json:"can_retry"`
	RetryFrom          *time.Time      `json:"retry_from,omitempty"`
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

// WithTranscripts adds the routes that read the Transcript of a meeting and retry a failed one, both with the
// same answer: 200 with status
// "unavailable", "in_progress", "ready", or "failed", and never lets the answer be cached. entries is empty
// unless the status is "ready", and holds the turns and the gaps of the recording in time order. A
// turn starts segment_offset_ms into the audio of its segment. can_retry is true only for a person who may
// retry it now, and retry_from says when that person may, once the daily limit is reached.
func WithTranscripts(service Transcripts) Option {
	return func(a *api, mux *http.ServeMux) {
		mux.HandleFunc(routeReadTranscript, a.answerTranscript(service.Read))
		mux.HandleFunc(routeRetryTranscript, a.answerTranscript(service.Retry))
	}
}

type transcriptAction func(ctx context.Context, member organizations.Member, id organizations.ID, meeting string) (transcripts.Transcript, error)

func (a *api) answerTranscript(act transcriptAction) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, ok := a.authenticateRequest(w, r)
		if !ok {
			return
		}
		found, err := act(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting))
		if err != nil {
			a.writeFailure(w, r, err)
			return
		}
		w.Header().Set(cacheControlHeader, privateNoStore)
		writeJSON(w, http.StatusOK, presentTranscript(found))
	}
}

func presentTranscript(transcript transcripts.Transcript) transcriptResponse {
	response := transcriptResponse{
		Status: string(transcript.Status), VoicesNeedChecking: transcript.VoicesNeedChecking, CanRetry: transcript.Retry.Allowed,
		Entries: make([]entryResponse, 0, len(transcript.Entries)),
	}
	if from := transcript.Retry.From; !from.IsZero() {
		response.RetryFrom = &from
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

package httpapi

import (
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const maxTurnBodyBytes = 128 << 10

type turnTextRequest struct {
	Text    string `json:"text"`
	Version int    `json:"version"`
}

func (a *api) correctTurn(service Transcripts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, ok := a.authenticateRequest(w, r)
		if !ok {
			return
		}
		var request turnTextRequest
		if !decodeStrictUpTo(w, r, &request, maxTurnBodyBytes) {
			return
		}
		seen := transcripts.SeenTurn{Number: r.PathValue(pathTurn), Version: request.Version}
		found, err := service.CorrectTurn(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting), seen, request.Text)
		if err != nil {
			a.writeFailure(w, r, err)
			return
		}
		writeTranscript(w, found)
	}
}

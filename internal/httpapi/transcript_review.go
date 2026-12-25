package httpapi

import (
	"net/http"
	"time"
)

type reviewRequest struct {
	Revision int `json:"revision"`
}

type reviewResponse struct {
	By string    `json:"by,omitempty"`
	At time.Time `json:"at"`
}

func (a *api) reviewTranscript(service Transcripts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, ok := a.authenticateRequest(w, r)
		if !ok {
			return
		}
		var request reviewRequest
		if !decodeStrict(w, r, &request) {
			return
		}
		found, err := service.Review(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting), request.Revision)
		if err != nil {
			a.writeFailure(w, r, err)
			return
		}
		writeTranscript(w, found)
	}
}

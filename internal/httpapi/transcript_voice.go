package httpapi

import "net/http"

type voiceNameRequest struct {
	Name string `json:"name"`
}

func (a *api) nameVoice(service Transcripts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, ok := a.authenticateRequest(w, r)
		if !ok {
			return
		}
		var request voiceNameRequest
		if !decodeStrict(w, r, &request) {
			return
		}
		found, err := service.NameVoice(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting), r.PathValue(pathVoice), request.Name)
		if err != nil {
			a.writeFailure(w, r, err)
			return
		}
		writeTranscript(w, found)
	}
}

func (a *api) unnameVoice(service Transcripts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, ok := a.authenticateRequest(w, r)
		if !ok {
			return
		}
		found, err := service.UnnameVoice(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting), r.PathValue(pathVoice))
		if err != nil {
			a.writeFailure(w, r, err)
			return
		}
		writeTranscript(w, found)
	}
}

package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routeDiscardAudio = "POST /organizations/{organization}/meetings/{meeting}/discard-audio"

	codeDiscardAudioDenied  errorCode = "discard_audio_denied"
	codeAudioNotDiscardable errorCode = "meeting_audio_not_discardable"
)

// AudioDiscarder discards the audio of finished recordings.
type AudioDiscarder interface {
	DiscardAudio(ctx context.Context, member organizations.Member, id organizations.ID, meeting string) (meetings.Meeting, error)
}

// WithAudioDiscard adds the route that discards the audio of a recording. It takes no body and answers 200
// with the meeting, whose audio_state is "discarded", also when the audio was discarded before, in which
// case nothing changes.
func WithAudioDiscard(discarder AudioDiscarder) Option {
	return func(a *api, mux *http.ServeMux) {
		a.discarder = discarder
		mux.HandleFunc(routeDiscardAudio, a.discardAudio)
	}
}

func (a *api) discardAudio(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	discarded, err := a.discarder.DiscardAudio(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, presentMeeting(discarded))
}

func classifyDiscard(err error) (apiError, bool) {
	switch {
	case errors.Is(err, meetings.ErrDiscardAudioDenied):
		return apiError{http.StatusForbidden, codeDiscardAudioDenied,
			"Only the Meeting Organizer discards a recording's audio, and only while placed in the meeting's Department as Manager or " +
				"Collaborator. Ask the Meeting Organizer, or an Organization Admin to restore your place in the Department."}, true
	case errors.Is(err, meetings.ErrAudioNotDiscardable):
		return apiError{http.StatusConflict, codeAudioNotDiscardable,
			"Audio can be discarded once the recording is finished, and this meeting is " + currentState(err) +
				". Finish the recording first, then discard its audio."}, true
	default:
		return classifyListen(err)
	}
}

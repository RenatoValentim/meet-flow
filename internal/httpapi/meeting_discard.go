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

	codeInvalidTranscriptChoice  errorCode = "invalid_transcript_choice"
	codeTranscriptChoiceRequired errorCode = "transcript_choice_required"
)

type discardRequest struct {
	Transcript string `json:"transcript"`
}

// AudioDiscarder discards the audio of finished recordings.
type AudioDiscarder interface {
	DiscardAudio(ctx context.Context, member organizations.Member, id organizations.ID, meeting string, choice meetings.TranscriptChoice) (meetings.Meeting, error)
}

// WithAudioDiscard adds the route that discards the audio of a recording. The body tells in transcript
// whether to "keep" the Transcript or to "erase" it too. It may be left out only while there is no ready
// Transcript, and is refused with 409 otherwise. It answers 200 with the meeting, whose audio_state is
// "discarded", also when the audio was discarded before, in which case nothing changes.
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
	var request discardRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	choice, err := meetings.ParseTranscriptChoice(request.Transcript)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	discarded, err := a.discarder.DiscardAudio(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting), choice)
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
	case errors.Is(err, meetings.ErrInvalidTranscriptChoice):
		return apiError{http.StatusBadRequest, codeInvalidTranscriptChoice,
			`Say what happens to the transcript: "keep" erases only the audio, "erase" erases the audio and the transcript.`}, true
	case errors.Is(err, meetings.ErrTranscriptUndecided):
		return apiError{http.StatusConflict, codeTranscriptChoiceRequired,
			"This meeting has a transcript. Nothing was erased. Choose whether to erase only the audio, or the audio and the transcript."}, true
	default:
		return classifyListen(err)
	}
}

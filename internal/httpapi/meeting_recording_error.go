package httpapi

import (
	"errors"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	codeStartDenied           errorCode = "start_denied"
	codeMeetingNotScheduled   errorCode = "meeting_not_scheduled"
	codeNoticeNotConfirmed    errorCode = "recording_notice_not_confirmed"
	codeNoticeSuperseded      errorCode = "recording_notice_superseded"
	codePresentNotParticipant errorCode = "present_not_participant"
	codeTooManyPresent        errorCode = "too_many_present"
	codePauseDenied           errorCode = "pause_denied"
	codeResumeDenied          errorCode = "resume_denied"
	codeTakeOverDenied        errorCode = "take_over_denied"
	codeMeetingNotRecording   errorCode = "meeting_not_recording"
	codeMeetingNotPaused      errorCode = "meeting_not_paused"
)

func classifyStart(err error) (apiError, bool) {
	switch {
	case errors.Is(err, meetings.ErrStartDenied):
		return apiError{http.StatusForbidden, codeStartDenied,
			"Only the Meeting Organizer starts recording, and only while placed in the meeting's Department as Manager or " +
				"Collaborator. Ask the Meeting Organizer, or an Organization Admin to restore your place in the Department."}, true
	case errors.Is(err, meetings.ErrMeetingNotScheduled):
		return apiError{http.StatusConflict, codeMeetingNotScheduled,
			"Recording already started for this meeting, or the meeting is no longer scheduled. Open the meeting to see its state."}, true
	case errors.Is(err, meetings.ErrNoticeNotConfirmed):
		return apiError{http.StatusBadRequest, codeNoticeNotConfirmed,
			"Recording starts only after the Recording Notice is given. Read the notice in effect, tell the people present, " +
				"and send its notice_id to confirm it."}, true
	case errors.Is(err, meetings.ErrNoticeSuperseded):
		return apiError{http.StatusConflict, codeNoticeSuperseded,
			"The Recording Notice you confirmed is not the one in effect any more. Read the current notice, give it, and confirm again."}, true
	case errors.Is(err, meetings.ErrPresentUnknown):
		return apiError{http.StatusBadRequest, codePresentNotParticipant,
			"Mark as present only participants of this meeting, by the id the participant list shows. " +
				"Add the missing people as participants first."}, true
	case errors.Is(err, meetings.ErrTooManyPresent):
		return apiError{http.StatusBadRequest, codeTooManyPresent,
			"A meeting has at most 100 participants, so at most 100 people can be marked as present. " +
				"Send only the participants who are in the room."}, true
	default:
		return classifyPause(err)
	}
}

func classifyPause(err error) (apiError, bool) {
	switch {
	case errors.Is(err, meetings.ErrPauseDenied):
		return apiError{http.StatusForbidden, codePauseDenied,
			"Only the Meeting Organizer pauses recording, and only while placed in the meeting's Department as Manager or " +
				"Collaborator. Ask the Meeting Organizer, or an Organization Admin to restore your place in the Department."}, true
	case errors.Is(err, meetings.ErrResumeDenied):
		return apiError{http.StatusForbidden, codeResumeDenied,
			"Only the Meeting Organizer resumes recording, and only while placed in the meeting's Department as Manager or " +
				"Collaborator. Ask the Meeting Organizer, or an Organization Admin to restore your place in the Department."}, true
	case errors.Is(err, meetings.ErrTakeOverDenied):
		return apiError{http.StatusForbidden, codeTakeOverDenied,
			"Only the Meeting Organizer continues a recording on another device, and only while placed in the meeting's Department as " +
				"Manager or Collaborator. Ask the Meeting Organizer, or an Organization Admin to restore your place in the Department."}, true
	case errors.Is(err, meetings.ErrMeetingNotRecording):
		return apiError{http.StatusConflict, codeMeetingNotRecording,
			"Only a meeting that is recording can be paused, and this one is " + currentState(err) + ". Open the meeting to see its state."}, true
	case errors.Is(err, meetings.ErrMeetingNotPaused):
		return apiError{http.StatusConflict, codeMeetingNotPaused,
			"Only a paused meeting can be resumed, and this one is " + currentState(err) + ". Open the meeting to see its state."}, true
	default:
		return classifyAudio(err)
	}
}

func currentState(err error) string {
	var refusal meetings.StateRefusal
	if errors.As(err, &refusal) {
		return string(refusal.Current)
	}
	return "in another state"
}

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
			"Mark as present only participants of this meeting, by the id the participant list shows, at most 100. " +
				"Add the missing people as participants first."}, true
	default:
		return apiError{}, false
	}
}

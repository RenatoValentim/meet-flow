package httpapi

import (
	"errors"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	codeInvalidMeetingTitle  errorCode = "invalid_meeting_title"
	codeInvalidMeetingAgenda errorCode = "invalid_meeting_agenda"
	codeMeetingNotFound      errorCode = "meeting_not_found"
	codeDepartmentInactive   errorCode = "department_inactive"
	codeMeetingCancelled     errorCode = "meeting_cancelled"
	codeEditDenied           errorCode = "edit_denied"
	codeCancelDenied         errorCode = "cancel_denied"
	codeParticipantsDenied   errorCode = "participants_denied"
	codeInvalidParticipant   errorCode = "invalid_participant"
	codeParticipantNotFound  errorCode = "participant_not_found"
	codeTooManyParticipants  errorCode = "too_many_participants"
	codeParticipantNotListed errorCode = "participant_not_listed"
	codeParticipantRecorded  errorCode = "participant_recorded"
)

func classifyMeetingDenial(err error) (apiError, bool) {
	switch {
	case errors.Is(err, meetings.ErrAccessDenied):
		return apiError{http.StatusForbidden, codeAccessDenied,
			"Only a Department Manager or Collaborator of the Department creates a meeting there. " +
				"Ask an Organization Admin to place you in the Department with one of those roles."}, true
	case errors.Is(err, meetings.ErrEditDenied):
		return apiError{http.StatusForbidden, codeEditDenied,
			"Only the Meeting Organizer or a Department Manager of the meeting's Department edits it, and the Meeting Organizer " +
				"only while placed in the Department as Manager or Collaborator. Ask one of them to make the change."}, true
	case errors.Is(err, meetings.ErrCancelDenied):
		return apiError{http.StatusForbidden, codeCancelDenied,
			"Only the Meeting Organizer or a Department Manager of the meeting's Department cancels it, and the Meeting Organizer " +
				"only while placed in the Department as Manager or Collaborator. Ask one of them to cancel it."}, true
	case errors.Is(err, meetings.ErrParticipantsDenied):
		return apiError{http.StatusForbidden, codeParticipantsDenied,
			"Only the Meeting Organizer or a Department Manager of the meeting's Department adds or removes participants, and the " +
				"Meeting Organizer only while placed in the Department as Manager or Collaborator. Ask one of them to change the participants."}, true
	default:
		return classifyMeeting(err)
	}
}

func classifyMeeting(err error) (apiError, bool) {
	switch {
	case errors.Is(err, meetings.ErrMeetingCancelled):
		return apiError{http.StatusConflict, codeMeetingCancelled,
			"This meeting was cancelled and can no longer be changed. You can still read it, " +
				"or create a new meeting."}, true
	case errors.Is(err, meetings.ErrMeetingNotFound):
		return apiError{http.StatusNotFound, codeMeetingNotFound,
			"We could not find that meeting. Check the link, or pick the meeting from your list."}, true
	case errors.Is(err, meetings.ErrInvalidTitle):
		return apiError{http.StatusBadRequest, codeInvalidMeetingTitle,
			"The title must have between 1 and 200 characters. Enter the meeting's title and try again."}, true
	case errors.Is(err, meetings.ErrInvalidAgenda):
		return apiError{http.StatusBadRequest, codeInvalidMeetingAgenda,
			"The agenda can have at most 10,000 characters. Shorten it, or leave it empty."}, true
	case errors.Is(err, meetings.ErrDepartmentInactive):
		return apiError{http.StatusConflict, codeDepartmentInactive,
			"That Department is inactive and takes no new meetings. Ask an Organization Admin to reactivate it."}, true
	default:
		return classifyParticipant(err)
	}
}

func classifyParticipant(err error) (apiError, bool) {
	switch {
	case errors.Is(err, meetings.ErrInvalidParticipant):
		return apiError{http.StatusBadRequest, codeInvalidParticipant,
			"Send either the membership_id of a colleague, or the name of a guest with an optional role. " +
				"Names and roles can have at most 200 characters."}, true
	case errors.Is(err, meetings.ErrParticipantNotFound):
		return apiError{http.StatusNotFound, codeParticipantNotFound,
			"We could not find that person among the active members of your Organization. " +
				"Check the membership_id, or add them as a guest with a name."}, true
	case errors.Is(err, meetings.ErrParticipantNotListed):
		return apiError{http.StatusNotFound, codeParticipantNotListed,
			"That person is not in this meeting's participant list. Open the list and use the id it shows."}, true
	case errors.Is(err, meetings.ErrParticipantRecorded):
		return apiError{http.StatusConflict, codeParticipantRecorded,
			"That person was marked present when recording started, so the record keeps them as a participant. " +
				"Leave them on the list."}, true
	case errors.Is(err, meetings.ErrTooManyParticipants):
		return apiError{http.StatusConflict, codeTooManyParticipants,
			"A meeting can have at most 100 participants. Create another meeting for the rest of the people."}, true
	default:
		return classifyNotice(err)
	}
}

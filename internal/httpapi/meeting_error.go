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
)

func classifyMeeting(err error) (apiError, bool) {
	switch {
	case errors.Is(err, meetings.ErrAccessDenied):
		return apiError{http.StatusForbidden, codeAccessDenied,
			"You may not do that with this meeting. Creating needs the Department Manager or Collaborator role, " +
				"and editing or cancelling needs the Meeting Organizer or a Department Manager. " +
				"Ask an Organization Admin to place you in the Department with the role you need."}, true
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
		return apiError{}, false
	}
}

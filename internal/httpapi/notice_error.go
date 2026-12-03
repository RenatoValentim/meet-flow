package httpapi

import (
	"errors"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const (
	codeInvalidNotice  errorCode = "invalid_recording_notice"
	codeNoticeNotFound errorCode = "recording_notice_not_found"
)

func classifyNotice(err error) (apiError, bool) {
	switch {
	case errors.Is(err, meetings.ErrInvalidNotice):
		return apiError{http.StatusBadRequest, codeInvalidNotice,
			"The Recording Notice must have between 1 and 20,000 characters. Write the text people will see and try again."}, true
	case errors.Is(err, meetings.ErrNoticeAccessDenied):
		return apiError{http.StatusForbidden, codeAccessDenied,
			"Only people who can create meetings in this Organization read its Recording Notice. " +
				"Ask an Organization Admin to place you in a Department as a Manager or Collaborator."}, true
	case errors.Is(err, meetings.ErrNoticeNotFound):
		return apiError{http.StatusNotFound, codeNoticeNotFound,
			"No Recording Notice has been published yet. Ask an Organization Admin to publish one."}, true
	default:
		return classifyStart(err)
	}
}

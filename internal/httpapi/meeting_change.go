package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
)

const jsonNull = "null"

type optionalTime struct {
	present bool
	at      *time.Time
}

func (o *optionalTime) UnmarshalJSON(data []byte) error {
	o.present = true
	if string(bytes.TrimSpace(data)) == jsonNull {
		o.at = nil
		return nil
	}
	var at time.Time
	if err := json.Unmarshal(data, &at); err != nil {
		return err
	}
	o.at = &at
	return nil
}

type meetingChangeRequest struct {
	Title       *string      `json:"title"`
	Agenda      *string      `json:"agenda"`
	ScheduledAt optionalTime `json:"scheduled_at"`

	Confidential *bool `json:"confidential"`
}

func (r meetingChangeRequest) changes() meetings.Changes {
	changes := meetings.Changes{Title: r.Title, Agenda: r.Agenda, Confidential: r.Confidential}
	if r.ScheduledAt.present {
		changes.Schedule = &meetings.Schedule{At: r.ScheduledAt.at}
	}
	return changes
}

func (a *api) editMeeting(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request meetingChangeRequest
	if !decodeStrictUpTo(w, r, &request, maxMeetingBodyBytes) {
		return
	}
	edited, err := a.meetings.Edit(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting), request.changes())
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, presentMeeting(edited))
}

func (a *api) cancelMeeting(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	cancelled, err := a.meetings.Cancel(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, presentMeeting(cancelled))
}

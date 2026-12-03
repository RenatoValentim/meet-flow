package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routeCreateMeeting = "POST /organizations/{organization}/departments/{department}/meetings"
	routeReadMeeting   = "GET /organizations/{organization}/meetings/{meeting}"
	pathMeeting        = "meeting"

	maxMeetingBodyBytes int64 = 64 << 10
)

// MeetingManager creates and reads meetings.
type MeetingManager interface {
	Create(ctx context.Context, member organizations.Member, id organizations.ID, input meetings.Input) (meetings.Meeting, error)
	Read(ctx context.Context, member organizations.Member, id organizations.ID, meeting string) (meetings.Meeting, error)
}

type meetingRequest struct {
	Title        string     `json:"title"`
	Agenda       string     `json:"agenda"`
	ScheduledAt  *time.Time `json:"scheduled_at"`
	Confidential bool       `json:"confidential"`
}

type meetingResponse struct {
	ID           string  `json:"id"`
	DepartmentID string  `json:"department_id"`
	OrganizerID  string  `json:"organizer_membership_id"`
	Title        string  `json:"title"`
	Agenda       string  `json:"agenda"`
	ScheduledAt  *string `json:"scheduled_at"`
	TimeZone     string  `json:"time_zone"`
	Status       string  `json:"status"`
	Confidential bool    `json:"confidential"`
}

// WithMeetings adds the routes that create and read meetings.
func WithMeetings(manager MeetingManager) Option {
	return func(a *api, mux *http.ServeMux) {
		a.meetings = manager
		mux.HandleFunc(routeCreateMeeting, a.createMeeting)
		mux.HandleFunc(routeReadMeeting, a.readMeeting)
	}
}

func presentMeeting(meeting meetings.Meeting) meetingResponse {
	response := meetingResponse{
		ID: string(meeting.ID), DepartmentID: string(meeting.Department), OrganizerID: string(meeting.Organizer),
		Title: meeting.Title, Agenda: meeting.Agenda, TimeZone: meeting.TimeZone, Status: string(meeting.Status),
		Confidential: meeting.Confidential,
	}
	if meeting.ScheduledAt != nil {
		scheduled := meeting.ScheduledAt.Format(time.RFC3339)
		response.ScheduledAt = &scheduled
	}
	return response
}

func (a *api) createMeeting(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request meetingRequest
	if !decodeStrictUpTo(w, r, &request, maxMeetingBodyBytes) {
		return
	}
	created, err := a.meetings.Create(r.Context(), memberOf(session), pathOrganizationID(r), meetings.Input{
		Department: r.PathValue(pathDepartment), Title: request.Title, Agenda: request.Agenda, ScheduledAt: request.ScheduledAt,
		Confidential: request.Confidential,
	})
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, presentMeeting(created))
}

func (a *api) readMeeting(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	found, err := a.meetings.Read(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, presentMeeting(found))
}

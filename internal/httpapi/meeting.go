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
	routeEditMeeting   = "PATCH /organizations/{organization}/meetings/{meeting}"
	routeCancelMeeting = "POST /organizations/{organization}/meetings/{meeting}/cancel"
	routeListMeetings  = "GET /organizations/{organization}/meetings"
	pathMeeting        = "meeting"
	queryDepartment    = "department"

	maxMeetingBodyBytes int64 = 64 << 10
)

// MeetingManager creates, reads, lists, edits, and cancels meetings.
type MeetingManager interface {
	Create(ctx context.Context, member organizations.Member, id organizations.ID, input meetings.Input) (meetings.Meeting, error)
	Read(ctx context.Context, member organizations.Member, id organizations.ID, meeting string) (meetings.Meeting, error)
	Edit(ctx context.Context, member organizations.Member, id organizations.ID, meeting string, changes meetings.Changes) (meetings.Meeting, error)
	Cancel(ctx context.Context, member organizations.Member, id organizations.ID, meeting string) (meetings.Meeting, error)
	List(ctx context.Context, member organizations.Member, id organizations.ID, filter meetings.Filter) ([]meetings.Meeting, error)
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

	AudioState     *string            `json:"audio_state"`
	AudioExpiresAt *string            `json:"audio_expires_at"`
	Deadline       *string            `json:"recording_deadline,omitempty"`
	Recording      *recordingResponse `json:"recording,omitempty"`

	CanDiscardAudio bool `json:"can_discard_audio,omitempty"`
}

// WithMeetings adds the routes that create, read, list, edit, and cancel meetings. Only reading one meeting tells in
// can_discard_audio that this person may discard its audio now.
func WithMeetings(manager MeetingManager) Option {
	return func(a *api, mux *http.ServeMux) {
		a.meetings = manager
		mux.HandleFunc(routeCreateMeeting, a.createMeeting)
		mux.HandleFunc(routeReadMeeting, a.readMeeting)
		mux.HandleFunc(routeEditMeeting, a.editMeeting)
		mux.HandleFunc(routeCancelMeeting, a.cancelMeeting)
		mux.HandleFunc(routeListMeetings, a.listMeetings)
	}
}

func presentMeeting(meeting meetings.Meeting) meetingResponse {
	response := meetingResponse{
		ID: string(meeting.ID), DepartmentID: string(meeting.Department), OrganizerID: string(meeting.Organizer),
		Title: meeting.Title, Agenda: meeting.Agenda, TimeZone: meeting.TimeZone, Status: string(meeting.Status),
		Confidential: meeting.Confidential, CanDiscardAudio: meeting.CanDiscardAudio,
	}
	if meeting.ScheduledAt != nil {
		scheduled := meeting.ScheduledAt.Format(time.RFC3339)
		response.ScheduledAt = &scheduled
	}
	return presentRecording(response, meeting)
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

type meetingListResponse struct {
	Meetings []meetingResponse `json:"meetings"`
}

func (a *api) listMeetings(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	filter := meetings.Filter{Department: r.URL.Query().Get(queryDepartment)}
	listed, err := a.meetings.List(r.Context(), memberOf(session), pathOrganizationID(r), filter)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	response := meetingListResponse{Meetings: make([]meetingResponse, 0, len(listed))}
	for _, meeting := range listed {
		response.Meetings = append(response.Meetings, presentMeeting(meeting))
	}
	writeJSON(w, http.StatusOK, response)
}

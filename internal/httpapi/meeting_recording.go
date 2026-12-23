package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routeStartRecording  = "POST /organizations/{organization}/meetings/{meeting}/recording"
	routePauseRecording  = "POST /organizations/{organization}/meetings/{meeting}/pause"
	routeResumeRecording = "POST /organizations/{organization}/meetings/{meeting}/resume"
	routeTakeOver        = "POST /organizations/{organization}/meetings/{meeting}/recording-device"
)

// MeetingRecorder starts, pauses, and resumes the recording of meetings.
type MeetingRecorder interface {
	Start(
		ctx context.Context, member organizations.Member, id organizations.ID, meeting string, input meetings.StartInput,
	) (meetings.Confirmation, error)
	Pause(ctx context.Context, member organizations.Member, id organizations.ID, meeting string) (meetings.Meeting, error)
	Resume(ctx context.Context, member organizations.Member, id organizations.ID, meeting string) (meetings.Meeting, error)
	TakeOverRecording(ctx context.Context, member organizations.Member, id organizations.ID, meeting string) (meetings.TakenOver, error)
}

type startRequest struct {
	NoticeID string   `json:"notice_id"`
	Present  []string `json:"present"`
}

type confirmedNoticeResponse struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	Source  string `json:"source"`
}

type confirmationResponse struct {
	MeetingID    string                  `json:"meeting_id"`
	Status       string                  `json:"status"`
	ConfirmedBy  string                  `json:"confirmed_by_membership_id"`
	ConfirmedAt  time.Time               `json:"confirmed_at"`
	Notice       confirmedNoticeResponse `json:"notice"`
	PresentIDs   []string                `json:"present"`
	DeviceSecret string                  `json:"recording_device_secret"`
}

// WithMeetingRecording adds the routes that confirm the Recording Notice and start recording, and that
// pause and resume it, and the route that continues it on another device.
func WithMeetingRecording(recorder MeetingRecorder) Option {
	return func(a *api, mux *http.ServeMux) {
		a.recorder = recorder
		mux.HandleFunc(routeStartRecording, a.startRecording)
		mux.HandleFunc(routePauseRecording, a.pauseRecording)
		mux.HandleFunc(routeResumeRecording, a.resumeRecording)
		mux.HandleFunc(routeTakeOver, a.takeOverRecording)
	}
}

func (a *api) startRecording(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request startRequest
	if !decodeStrictUpTo(w, r, &request, maxMeetingBodyBytes) {
		return
	}
	confirmed, err := a.recorder.Start(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting),
		meetings.StartInput{Notice: request.NoticeID, Present: request.Present})
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	present := make([]string, len(confirmed.Present))
	for i, participant := range confirmed.Present {
		present[i] = string(participant)
	}
	writeJSON(w, http.StatusCreated, confirmationResponse{
		MeetingID: string(confirmed.Meeting), Status: string(meetings.StatusRecording), ConfirmedBy: string(confirmed.Membership),
		ConfirmedAt: confirmed.ConfirmedAt,
		Notice:      confirmedNoticeResponse{ID: string(confirmed.NoticeID), Version: confirmed.NoticeVersion, Source: string(confirmed.NoticeSource)},
		PresentIDs:  present, DeviceSecret: confirmed.DeviceSecret,
	})
}

func (a *api) pauseRecording(w http.ResponseWriter, r *http.Request) {
	a.changeRecording(w, r, a.recorder.Pause)
}

func (a *api) resumeRecording(w http.ResponseWriter, r *http.Request) {
	a.changeRecording(w, r, a.recorder.Resume)
}

func (a *api) changeRecording(
	w http.ResponseWriter, r *http.Request,
	change func(context.Context, organizations.Member, organizations.ID, string) (meetings.Meeting, error),
) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	changed, err := change(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, presentMeeting(changed))
}

type takeOverResponse struct {
	MeetingID    string `json:"meeting_id"`
	DeviceSecret string `json:"recording_device_secret"`
	NextSegment  int    `json:"next_segment"`
}

func (a *api) takeOverRecording(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	taken, err := a.recorder.TakeOverRecording(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, takeOverResponse{MeetingID: string(taken.Meeting), DeviceSecret: taken.DeviceSecret, NextSegment: taken.NextSegment})
}

package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const routeStartRecording = "POST /organizations/{organization}/meetings/{meeting}/recording"

// MeetingRecorder starts the recording of meetings.
type MeetingRecorder interface {
	Start(
		ctx context.Context, member organizations.Member, id organizations.ID, meeting string, input meetings.StartInput,
	) (meetings.Confirmation, error)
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
	MeetingID   string                  `json:"meeting_id"`
	Status      string                  `json:"status"`
	ConfirmedBy string                  `json:"confirmed_by_membership_id"`
	ConfirmedAt time.Time               `json:"confirmed_at"`
	Notice      confirmedNoticeResponse `json:"notice"`
	PresentIDs  []string                `json:"present"`
}

// WithMeetingRecording adds the route that confirms the Recording Notice and starts recording.
func WithMeetingRecording(recorder MeetingRecorder) Option {
	return func(a *api, mux *http.ServeMux) {
		a.recorder = recorder
		mux.HandleFunc(routeStartRecording, a.startRecording)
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
		PresentIDs:  present,
	})
}

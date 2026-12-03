package httpapi

import (
	"context"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routeMeetingParticipants = "/organizations/{organization}/meetings/{meeting}/participants"
	routeMeetingParticipant  = routeMeetingParticipants + "/{participant}"
	pathParticipant          = "participant"
)

// MeetingParticipants adds, removes, and lists the participants of meetings.
type MeetingParticipants interface {
	AddParticipant(
		ctx context.Context, member organizations.Member, id organizations.ID, meeting string, input meetings.ParticipantInput,
	) (meetings.Participant, error)
	RemoveParticipant(
		ctx context.Context, member organizations.Member, id organizations.ID, meeting, participant string,
	) error
	Participants(ctx context.Context, member organizations.Member, id organizations.ID, meeting string) ([]meetings.Participant, error)
}

type participantRequest struct {
	MembershipID string `json:"membership_id"`
	Name         string `json:"name"`
	Role         string `json:"role"`
}

type participantResponse struct {
	ID           string `json:"id"`
	Internal     bool   `json:"internal"`
	MembershipID string `json:"membership_id,omitempty"`
	Name         string `json:"name,omitempty"`
	Role         string `json:"role,omitempty"`
}

type participantsResponse struct {
	Participants []participantResponse `json:"participants"`
}

// WithMeetingParticipants adds the routes that add, remove, and list the participants of a meeting.
func WithMeetingParticipants(manager MeetingParticipants) Option {
	return func(a *api, mux *http.ServeMux) {
		a.participants = manager
		mux.HandleFunc(http.MethodPost+" "+routeMeetingParticipants, a.addParticipant)
		mux.HandleFunc(http.MethodGet+" "+routeMeetingParticipants, a.listParticipants)
		mux.HandleFunc(http.MethodDelete+" "+routeMeetingParticipant, a.removeParticipant)
	}
}

func presentParticipant(participant meetings.Participant) participantResponse {
	return participantResponse{
		ID: string(participant.ID), Internal: participant.Membership != "", MembershipID: string(participant.Membership),
		Name: participant.Name, Role: participant.Role,
	}
}

func (a *api) addParticipant(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request participantRequest
	if !decodeStrictUpTo(w, r, &request, maxMeetingBodyBytes) {
		return
	}
	added, err := a.participants.AddParticipant(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting),
		meetings.ParticipantInput{Membership: request.MembershipID, Name: request.Name, Role: request.Role})
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, presentParticipant(added))
}

func (a *api) removeParticipant(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	err := a.participants.RemoveParticipant(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting),
		r.PathValue(pathParticipant))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) listParticipants(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	listed, err := a.participants.Participants(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	response := participantsResponse{Participants: make([]participantResponse, 0, len(listed))}
	for _, participant := range listed {
		response.Participants = append(response.Participants, presentParticipant(participant))
	}
	writeJSON(w, http.StatusOK, response)
}

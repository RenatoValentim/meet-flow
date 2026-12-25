package httpapi

import (
	"context"
	"net/http"
	"strconv"

	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const (
	routeCorrectTurn = "PUT /organizations/{organization}/meetings/{meeting}/transcript/turns/{turn}/text"
	routeGiveTurn    = "PUT /organizations/{organization}/meetings/{meeting}/transcript/turns/{turn}/voice"
	routeSplitTurn   = "POST /organizations/{organization}/meetings/{meeting}/transcript/turns/{turn}/split"
	routeJoinTurns   = "POST /organizations/{organization}/meetings/{meeting}/transcript/turns/{turn}/join"

	pathTurn = "turn"

	maxTurnBodyBytes = 128 << 10
)

// TurnCorrections corrects the turns of a Transcript.
type TurnCorrections interface {
	CorrectTurn(ctx context.Context, member organizations.Member, id organizations.ID, meeting string, seen transcripts.SeenTurn, text string) (transcripts.Transcript, error)
	GiveTurn(ctx context.Context, member organizations.Member, id organizations.ID, meeting string, seen transcripts.SeenTurn, voice string) (transcripts.Transcript, error)
	SplitTurn(ctx context.Context, member organizations.Member, id organizations.ID, meeting string, seen transcripts.SeenTurn, at int) (transcripts.Transcript, error)
	JoinTurns(ctx context.Context, member organizations.Member, id organizations.ID, meeting string, seen, next transcripts.SeenTurn) (transcripts.Transcript, error)
}

type turnTextRequest struct {
	Text    string `json:"text"`
	Version int    `json:"version"`
}

type turnVoiceRequest struct {
	Voice   string `json:"voice"`
	Version int    `json:"version"`
}

type turnSplitRequest struct {
	At      int `json:"at"`
	Version int `json:"version"`
}

type turnJoinRequest struct {
	Version     int `json:"version"`
	Next        int `json:"next"`
	NextVersion int `json:"next_version"`
}

// WithTurnCorrections adds the routes that correct the text of a turn, give it to another voice, split it after a
// number of characters, and join the next turn to it. All answer as the route that reads the Transcript does.
// Each request sends the version of the turn it was based on, 0 for what the service returned, and is refused
// with 409 when the turn has another version by then. A turn given with no voice gets a new one.
func WithTurnCorrections(service TurnCorrections) Option {
	return func(a *api, mux *http.ServeMux) {
		mux.HandleFunc(routeCorrectTurn, answerTurn(a, func() *turnTextRequest { return new(turnTextRequest) }, func(r *http.Request, act turnAction, body *turnTextRequest) (transcripts.Transcript, error) {
			return service.CorrectTurn(r.Context(), act.member, act.organization, act.meeting, act.seen(body.Version), body.Text)
		}))
		mux.HandleFunc(routeGiveTurn, answerTurn(a, func() *turnVoiceRequest { return new(turnVoiceRequest) }, func(r *http.Request, act turnAction, body *turnVoiceRequest) (transcripts.Transcript, error) {
			return service.GiveTurn(r.Context(), act.member, act.organization, act.meeting, act.seen(body.Version), body.Voice)
		}))
		mux.HandleFunc(routeSplitTurn, answerTurn(a, func() *turnSplitRequest { return new(turnSplitRequest) }, func(r *http.Request, act turnAction, body *turnSplitRequest) (transcripts.Transcript, error) {
			return service.SplitTurn(r.Context(), act.member, act.organization, act.meeting, act.seen(body.Version), body.At)
		}))
		mux.HandleFunc(routeJoinTurns, answerTurn(a, func() *turnJoinRequest { return new(turnJoinRequest) }, func(r *http.Request, act turnAction, body *turnJoinRequest) (transcripts.Transcript, error) {
			next := transcripts.SeenTurn{Number: body.Next, Version: body.NextVersion}
			return service.JoinTurns(r.Context(), act.member, act.organization, act.meeting, act.seen(body.Version), next)
		}))
	}
}

type turnAction struct {
	member       organizations.Member
	organization organizations.ID
	meeting      string
	turn         int
}

func (t turnAction) seen(version int) transcripts.SeenTurn {
	return transcripts.SeenTurn{Number: t.turn, Version: version}
}

func answerTurn[T requestBody](
	a *api, empty func() T, correct func(r *http.Request, act turnAction, body T) (transcripts.Transcript, error),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, ok := a.authenticateRequest(w, r)
		if !ok {
			return
		}
		body := empty()
		if !decodeStrictUpTo(w, r, body, maxTurnBodyBytes) {
			return
		}
		turn, err := strconv.Atoi(r.PathValue(pathTurn))
		if err != nil {
			a.writeFailure(w, r, transcripts.ErrTurnNotFound)
			return
		}
		found, err := correct(r, turnAction{member: memberOf(session), organization: pathOrganizationID(r), meeting: r.PathValue(pathMeeting), turn: turn}, body)
		if err != nil {
			a.writeFailure(w, r, err)
			return
		}
		writeTranscript(w, found)
	}
}

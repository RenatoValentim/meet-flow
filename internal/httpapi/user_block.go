package httpapi

import (
	"context"
	"net/http"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const routeUserBlock = "PUT /platform/blocks"

// UserBlocker blocks Users across the platform.
type UserBlocker interface {
	SetBlock(ctx context.Context, session identity.CurrentSession, email string, blocked bool) error
}

type blockRequest struct {
	Email   string `json:"email"`
	Blocked bool   `json:"blocked"`
}

// WithUserBlocks adds the route that blocks and unblocks Users.
func WithUserBlocks(blocker UserBlocker) Option {
	return func(a *api, mux *http.ServeMux) {
		a.blocker = blocker
		mux.HandleFunc(routeUserBlock, a.setBlock)
	}
}

func (a *api) setBlock(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request blockRequest
	if !decodeStrict(w, r, &request) {
		return
	}
	if err := a.blocker.SetBlock(r.Context(), session, request.Email, request.Blocked); err != nil {
		a.writeFailure(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routePublishPlatformNotice     = "POST /platform/recording-notices"
	routePublishOrganizationNotice = "POST /organizations/{organization}/recording-notices"
	routeReadNotice                = "GET /organizations/{organization}/recording-notice"

	maxNoticeBodyBytes int64 = 128 << 10
)

// NoticeManager publishes and reads Recording Notices.
type NoticeManager interface {
	PublishPlatform(ctx context.Context, actor identity.UserID, text string) (meetings.Notice, error)
	PublishOrganization(ctx context.Context, member organizations.Member, id organizations.ID, text string) (meetings.Notice, error)
	InEffect(ctx context.Context, member organizations.Member, id organizations.ID) (meetings.Notice, error)
}

type noticeRequest struct {
	Text string `json:"text"`
}

type noticeResponse struct {
	ID          string    `json:"id"`
	Version     int       `json:"version"`
	Source      string    `json:"source"`
	Text        string    `json:"text"`
	PublishedAt time.Time `json:"published_at"`
}

// WithRecordingNotices adds the routes that publish and read Recording Notices.
func WithRecordingNotices(manager NoticeManager) Option {
	return func(a *api, mux *http.ServeMux) {
		a.notices = manager
		mux.HandleFunc(routePublishPlatformNotice, a.publishPlatformNotice)
		mux.HandleFunc(routePublishOrganizationNotice, a.publishOrganizationNotice)
		mux.HandleFunc(routeReadNotice, a.readNotice)
	}
}

func presentNotice(notice meetings.Notice) noticeResponse {
	return noticeResponse{ID: string(notice.ID), Version: notice.Version, Source: string(notice.Source), Text: notice.Text,
		PublishedAt: notice.PublishedAt}
}

func (a *api) publishPlatformNotice(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request noticeRequest
	if !decodeStrictUpTo(w, r, &request, maxNoticeBodyBytes) {
		return
	}
	published, err := a.notices.PublishPlatform(r.Context(), session.UserID, request.Text)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, presentNotice(published))
}

func (a *api) publishOrganizationNotice(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	var request noticeRequest
	if !decodeStrictUpTo(w, r, &request, maxNoticeBodyBytes) {
		return
	}
	published, err := a.notices.PublishOrganization(r.Context(), memberOf(session), pathOrganizationID(r), request.Text)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, presentNotice(published))
}

func (a *api) readNotice(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	found, err := a.notices.InEffect(r.Context(), memberOf(session), pathOrganizationID(r))
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, presentNotice(found))
}

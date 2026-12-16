package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	routeListen = "GET /organizations/{organization}/meetings/{meeting}/audio/segments/{segment}"

	contentLengthHeader = "Content-Length"
	noSniffHeader       = "X-Content-Type-Options"
	privateNoStore      = "private, no-store"
	noSniff             = "nosniff"

	unknownSegment  = -1
	listenWriteSpan = 20 * time.Second
)

// AudioListener prepares the audio of a recording to be heard.
type AudioListener interface {
	ListenToSegment(
		ctx context.Context, member organizations.Member, id organizations.ID, meeting string, segment int,
	) (meetings.SegmentAudio, error)
}

// WithMeetingListening adds the route that plays one segment of a meeting's audio. It answers 200 with
// the chunks of the segment joined in order as the body, its media type in Content-Type, and its size in
// Content-Length. The audio is streamed one chunk at a time and is never cached.
func WithMeetingListening(listener AudioListener) Option {
	return func(a *api, mux *http.ServeMux) {
		a.listener = listener
		mux.HandleFunc(routeListen, a.listen)
	}
}

func (a *api) listen(w http.ResponseWriter, r *http.Request) {
	session, ok := a.authenticateRequest(w, r)
	if !ok {
		return
	}
	segment, err := strconv.Atoi(r.PathValue(pathSegment))
	if err != nil {
		segment = unknownSegment
	}
	audio, err := a.listener.ListenToSegment(r.Context(), memberOf(session), pathOrganizationID(r), r.PathValue(pathMeeting), segment)
	if err != nil {
		a.writeFailure(w, r, err)
		return
	}
	header := w.Header()
	header.Set(contentTypeHeader, audio.MediaType)
	header.Set(contentLengthHeader, strconv.FormatInt(audio.Size, 10))
	header.Set(cacheControlHeader, privateNoStore)
	header.Set(noSniffHeader, noSniff)
	body := &patientWriter{w: w, control: http.NewResponseController(w)}
	if err := audio.Stream(r.Context(), body); err != nil {
		a.failStream(w, r, body, err)
	}
}

func (a *api) failStream(w http.ResponseWriter, r *http.Request, body *patientWriter, err error) {
	if body.written {
		a.logger.ErrorContext(r.Context(), "audio stream failed",
			slog.String(logKeyRoute, r.Pattern), slog.String(logKeyError, err.Error()))
		panic(http.ErrAbortHandler)
	}
	header := w.Header()
	header.Del(contentLengthHeader)
	header.Del(noSniffHeader)
	a.writeFailure(w, r, err)
}

type patientWriter struct {
	w       http.ResponseWriter
	control *http.ResponseController
	written bool
}

func (p *patientWriter) Write(chunk []byte) (int, error) {
	_ = p.control.SetWriteDeadline(time.Now().Add(listenWriteSpan))
	p.written = true
	return p.w.Write(chunk)
}

var _ io.Writer = (*patientWriter)(nil)

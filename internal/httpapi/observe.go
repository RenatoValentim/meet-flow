package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
)

const (
	cacheControlHeader = "Cache-Control"
	noStore            = "no-store"

	logKeyRoute    = "route"
	logKeyStatus   = "status"
	logKeyDuration = "duration"
	logKeyError    = "error"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(status int) {
	s.status = status
	s.ResponseWriter.WriteHeader(status)
}

func (a *api) observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		r = r.WithContext(ratelimit.WithClient(r.Context(), a.clientAddress(r)))
		w.Header().Set(cacheControlHeader, noStore)
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(recorder, r)

		a.logger.InfoContext(r.Context(), "request",
			slog.String(logKeyRoute, r.Pattern),
			slog.Int(logKeyStatus, recorder.status),
			slog.Duration(logKeyDuration, time.Since(started)),
		)
	})
}

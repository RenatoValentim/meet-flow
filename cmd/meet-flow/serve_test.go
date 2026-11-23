package main

import (
	"log/slog"
	"net/http"
	"testing"
	"time"
)

func TestServerLimitsSlowAndOversizedRequests(t *testing.T) {
	server := newServer(http.NotFoundHandler(), slog.DiscardHandler)

	limits := map[string]time.Duration{
		"read header": server.ReadHeaderTimeout,
		"read":        server.ReadTimeout,
		"write":       server.WriteTimeout,
		"idle":        server.IdleTimeout,
	}
	for name, limit := range limits {
		if limit <= 0 || limit > time.Minute {
			t.Errorf("%s timeout = %s", name, limit)
		}
	}
	if server.MaxHeaderBytes <= 0 || server.MaxHeaderBytes > 64<<10 {
		t.Errorf("max header bytes = %d", server.MaxHeaderBytes)
	}
}

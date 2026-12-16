package main

import (
	"context"
	"log/slog"
	"time"
)

const autoStopInterval = 30 * time.Second

type overdueStopper interface {
	StopOverdue(ctx context.Context) (int, error)
}

// runAutoStop stops the recordings that reached their deadline every interval until ctx ends, and logs
// each failure without stopping.
func runAutoStop(ctx context.Context, stopper overdueStopper, interval time.Duration, logger *slog.Logger) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if _, err := stopper.StopOverdue(ctx); err != nil && ctx.Err() == nil {
			logger.ErrorContext(ctx, "automatic stop of recordings failed", slog.String("error", err.Error()))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

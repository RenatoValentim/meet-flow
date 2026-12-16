package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

const audioExpiryInterval = time.Hour

type audioExpirer interface {
	ExpireAudio(ctx context.Context) (meetings.ExpiryResult, error)
}

// runAudioExpiry expires due audio when it starts and then every interval, until ctx is done, so audio
// is deleted with nobody using the platform. It logs every failure and keeps running.
func runAudioExpiry(ctx context.Context, expirer audioExpirer, interval time.Duration, logger *slog.Logger) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		expireAudioOnce(ctx, expirer, logger)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func startAudioExpiry(ctx context.Context, deps handlerDependencies) (stop func(), err error) {
	service, err := newMeetingService(deps, postgres.NewStore(deps.pool))
	if err != nil {
		return nil, err
	}
	expiryCtx, cancel := context.WithCancel(ctx)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		runAudioExpiry(expiryCtx, service, audioExpiryInterval, deps.logger)
	}()
	return func() {
		cancel()
		<-finished
	}, nil
}

func expireAudioOnce(ctx context.Context, expirer audioExpirer, logger *slog.Logger) {
	if ctx.Err() != nil {
		return
	}
	result, err := expirer.ExpireAudio(ctx)
	if err != nil {
		logger.ErrorContext(ctx, "audio due for expiry could not be listed", slog.String("error", err.Error()))
		return
	}
	for _, failure := range result.Failures {
		logger.ErrorContext(ctx, "audio expiry failed", slog.String("organization", string(failure.Organization)),
			slog.String("meeting", string(failure.Meeting)), slog.String("error", failure.Err.Error()))
	}
}

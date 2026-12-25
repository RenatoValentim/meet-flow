package main

import (
	"context"

	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

type backgroundJob func(ctx context.Context, deps handlerDependencies) (stop func(), err error)

// startBackgroundJobs starts everything the platform does with nobody asking for it. stop ends every job and
// waits for them. When a job cannot start, those already started are stopped.
func startBackgroundJobs(ctx context.Context, deps handlerDependencies) (stop func(), err error) {
	var stops []func()
	stop = func() {
		for _, stopJob := range stops {
			stopJob()
		}
	}
	for _, start := range []backgroundJob{startAutoStop, startAudioExpiry, startTranscription} {
		stopJob, err := start(ctx, deps)
		if err != nil {
			stop()
			return nil, err
		}
		stops = append(stops, stopJob)
	}
	return stop, nil
}

func startAutoStop(ctx context.Context, deps handlerDependencies) (stop func(), err error) {
	stopper, err := newMeetingService(deps, postgres.NewStore(deps.pool))
	if err != nil {
		return nil, err
	}
	running, cancel := context.WithCancel(ctx)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		runAutoStop(running, stopper, autoStopInterval, deps.logger)
	}()
	return func() {
		cancel()
		<-stopped
	}, nil
}

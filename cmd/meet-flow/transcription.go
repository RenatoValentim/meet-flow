package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
	"github.com/RenatoValentim/meet-flow/internal/secretbox"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const transcriptionInterval = 5 * time.Second

type transcriber interface {
	TranscribeWaiting(ctx context.Context) ([]transcripts.Failure, error)
}

func newTranscriptService(deps handlerDependencies, store *postgres.Store, recordings *meetings.Service) (*transcripts.Service, error) {
	box, err := secretbox.New(deps.transcriptKey, rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("create transcript secret box: %w", err)
	}
	return transcripts.NewService(transcripts.Dependencies{
		Clock: deps.clock, Randomness: rand.Reader, Meetings: recordings, Recordings: recordings, Speech: deps.speech,
		Jobs: store, Unfinished: store, Store: store, Retries: store, VoiceNames: store, Corrections: store, Reviews: store, Sealer: box,
	}), nil
}

// startTranscription transcribes finished recordings in the background until stop is called, which waits for
// the running job to be given back. With no speech service it does nothing.
func startTranscription(ctx context.Context, deps handlerDependencies) (stop func(), err error) {
	if deps.speech == nil {
		return func() {}, nil
	}
	store := postgres.NewStore(deps.pool)
	recordings, err := newMeetingService(deps, store)
	if err != nil {
		return nil, err
	}
	service, err := newTranscriptService(deps, store, recordings)
	if err != nil {
		return nil, err
	}
	running, cancel := context.WithCancel(ctx)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		runTranscription(running, service, transcriptionInterval, deps.logger)
	}()
	return func() {
		cancel()
		<-finished
	}, nil
}

// runTranscription transcribes waiting recordings when it starts and then every interval, until ctx is
// done. It logs every failure with identifiers only and keeps running.
func runTranscription(ctx context.Context, service transcriber, interval time.Duration, logger *slog.Logger) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		transcribeOnce(ctx, service, logger)
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

func transcribeOnce(ctx context.Context, service transcriber, logger *slog.Logger) {
	failures, err := service.TranscribeWaiting(ctx)
	if err != nil && ctx.Err() == nil {
		logger.ErrorContext(ctx, "waiting transcripts could not be listed", slog.String("error", err.Error()))
	}
	for _, failure := range failures {
		level := slog.LevelWarn
		if failure.Final {
			level = slog.LevelError
		}
		logger.Log(ctx, level, "transcription failed", slog.Bool("final", failure.Final), slog.String("organization", string(failure.Organization)),
			slog.String("meeting", string(failure.Meeting)), slog.String("error", failure.Err.Error()))
	}
}

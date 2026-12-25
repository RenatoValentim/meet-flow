package main

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/logging"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

type scriptedTranscriber struct {
	runs int
	stop context.CancelFunc
}

func (s *scriptedTranscriber) TranscribeWaiting(context.Context) ([]transcripts.Failure, error) {
	s.runs++
	switch s.runs {
	case 1:
		return []transcripts.Failure{{
			Waiting: transcripts.Waiting{Organization: "org-1", Meeting: "meeting-1"}, Err: transcripts.ServiceError{Code: "quota"},
		}, {
			Waiting: transcripts.Waiting{Organization: "org-1", Meeting: "meeting-2"}, Final: true, Err: transcripts.ServiceError{Code: "refused"},
		}}, nil
	case 2:
		return nil, errors.New("cannot list")
	default:
		s.stop()
		return nil, context.Canceled
	}
}

func TestComponentEveryTranscriptionFailureIsLoggedAndTheNextRunStillHappensUntilStopped(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	logs := &syncBuffer{}
	service := &scriptedTranscriber{stop: cancel}

	runTranscription(ctx, service, time.Millisecond, slog.New(logging.NewHandler(logs)))

	for _, want := range []string{"org-1", "meeting-1", "quota", "cannot list", "WARN", `"final":true`} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs do not mention %q: %s", want, logs)
		}
	}
	if service.runs != 3 || strings.Contains(logs.String(), context.Canceled.Error()) {
		t.Errorf("%d runs, logs %s", service.runs, logs)
	}
}

package main

import (
	"errors"

	"github.com/RenatoValentim/meet-flow/internal/simulatedspeech"
)

const (
	envTranscriptKey        = "MEET_FLOW_TRANSCRIPT_KEY"
	envTranscriptionService = "MEET_FLOW_TRANSCRIPTION_SERVICE"

	serviceNone      speechServiceName = ""
	serviceSimulated speechServiceName = "simulated"
)

type speechServiceName string

type transcriptionSettings struct {
	key     []byte
	service speechServiceName
}

// transcriptionConfig reads how recordings are transcribed. The key is always required, because it opens the
// Transcripts already stored. With no service named, nothing is transcribed.
func transcriptionConfig(getenv func(string) string) (transcriptionSettings, error) {
	key, err := base64Key(getenv, envTranscriptKey)
	if err != nil {
		return transcriptionSettings{}, err
	}
	service := speechServiceName(getenv(envTranscriptionService))
	if service != serviceNone && service != serviceSimulated {
		return transcriptionSettings{}, errors.New(envTranscriptionService + " must be empty or " + string(serviceSimulated))
	}
	return transcriptionSettings{key: key, service: service}, nil
}

func (s transcriptionSettings) applyTo(deps handlerDependencies) handlerDependencies {
	deps.transcriptKey = s.key
	if s.service == serviceSimulated {
		deps.speech = simulatedspeech.New()
	}
	return deps
}

package main

import (
	"context"
	"encoding/base64"
	"io"
	"strings"
	"testing"
)

func TestRunNamesAMissingServeSetting(t *testing.T) {
	validKey := base64.StdEncoding.EncodeToString(make([]byte, 32))
	cases := []struct {
		name     string
		env      map[string]string
		mentions string
	}{
		{"serve without public base url", map[string]string{envListenAddress: "127.0.0.1:0", envSecondFactorKey: validKey}, envPublicBaseURL},
		{"serve without smtp address", map[string]string{
			envListenAddress: "127.0.0.1:0", envSecondFactorKey: validKey, envPublicBaseURL: testBaseURL}, envSMTPAddress},
		{"serve without mail sender", map[string]string{
			envListenAddress: "127.0.0.1:0", envSecondFactorKey: validKey, envPublicBaseURL: testBaseURL,
			envSMTPAddress: "localhost:25"}, envMailFrom},
		{"serve without audio key", mailSettings(validKey, nil), envAudioKey},
		{"serve with a short audio key", mailSettings(validKey, map[string]string{
			envAudioKey: base64.StdEncoding.EncodeToString(make([]byte, 16)), envAudioDirectory: "/var/audio"}), envAudioKey},
		{"serve with an undecodable audio key", mailSettings(validKey, map[string]string{
			envAudioKey: "!!!", envAudioDirectory: "/var/audio"}), envAudioKey},
		{"serve without audio directory", mailSettings(validKey, map[string]string{envAudioKey: validKey}), envAudioDirectory},
		{"serve without transcript key", mailSettings(validKey, map[string]string{
			envAudioKey: validKey, envAudioDirectory: "/var/audio"}), envTranscriptKey},
		{"serve with an unknown transcription service", mailSettings(validKey, map[string]string{
			envAudioKey: validKey, envAudioDirectory: "/var/audio", envTranscriptKey: validKey, envTranscriptionService: "other"}), envTranscriptionService},
		{"serve without database", mailSettings(validKey, map[string]string{
			envAudioKey: validKey, envAudioDirectory: "/var/audio", envTranscriptKey: validKey}), envApplicationDatabaseURL},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var stderr strings.Builder
			code := run(context.Background(), invocation{
				args: []string{commandServe}, stdin: strings.NewReader(""), stdout: io.Discard, stderr: &stderr,
				getenv: func(key string) string { return c.env[key] },
			})
			if code != exitFailure || !strings.Contains(stderr.String(), c.mentions) {
				t.Errorf("exit %d, stderr %q does not mention %s", code, stderr.String(), c.mentions)
			}
		})
	}
}

func mailSettings(validKey string, more map[string]string) map[string]string {
	settings := map[string]string{
		envListenAddress: "127.0.0.1:0", envSecondFactorKey: validKey, envPublicBaseURL: testBaseURL,
		envSMTPAddress: "localhost:25", envMailFrom: "noreply@meet.example",
	}
	for key, value := range more {
		settings[key] = value
	}
	return settings
}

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
		{"serve without database", map[string]string{
			envListenAddress: "127.0.0.1:0", envSecondFactorKey: validKey, envPublicBaseURL: testBaseURL,
			envSMTPAddress: "localhost:25", envMailFrom: "noreply@meet.example"}, envApplicationDatabaseURL},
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

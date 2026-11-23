package main

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) {
	return 0, errors.New("output closed")
}

func TestFunctionalBootstrapFailsWhenTheEnrollmentCannotBeShown(t *testing.T) {
	h := newHarness(t)
	var stderr strings.Builder

	code := run(context.Background(), invocation{
		args:   []string{commandCreateFirstPlatformAdmin, adminEmail},
		stdin:  strings.NewReader(adminPassword + "\n"),
		stdout: brokenWriter{},
		stderr: &stderr,
		getenv: h.getenv,
	})

	if code != exitFailure {
		t.Errorf("exit %d", code)
	}
	if !strings.Contains(stderr.String(), "enrollment") {
		t.Errorf("stderr %q", stderr.String())
	}
}

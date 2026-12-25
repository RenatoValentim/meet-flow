package main

import (
	"strings"
	"testing"
)

func TestFunctionalServeRefusesTheSchemaOwnerConnection(t *testing.T) {
	h := newHarness(t)
	h.env[envListenAddress] = "127.0.0.1:0"
	h.env[envApplicationDatabaseURL] = h.env[envDatabaseURL]

	code, stdout, stderr := h.command("", commandServe)

	if code != exitFailure {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(stderr, envApplicationDatabaseURL) || !strings.Contains(stderr, "restricted") {
		t.Errorf("stderr does not explain the next step: %q", stderr)
	}
	if strings.Contains(stdout, "listening") {
		t.Errorf("served with the schema owner: %q", stdout)
	}
}

func TestFunctionalServeReportsAnUnusableApplicationConnection(t *testing.T) {
	h := newHarness(t)
	h.env[envListenAddress] = "127.0.0.1:0"
	h.env[envApplicationDatabaseURL] = "postgres://user:hunter2@127.0.0.1:1/db?connect_timeout=1"

	code, _, stderr := h.command("", commandServe)

	if code != exitFailure {
		t.Fatalf("exit %d", code)
	}
	if strings.Contains(stderr, "hunter2") {
		t.Errorf("stderr echoes the password: %q", stderr)
	}
}

func TestRunReportsAnUnparsableApplicationConnectionWithoutEchoingIt(t *testing.T) {
	h := &harness{t: t, env: map[string]string{
		envListenAddress: "127.0.0.1:0", envSecondFactorKey: strings.Repeat("A", 43) + "=",
		envPublicBaseURL: testBaseURL, envSMTPAddress: "127.0.0.1:1", envMailFrom: "noreply@meet.example",
		envAudioKey: strings.Repeat("B", 43) + "=", envAudioDirectory: t.TempDir(), envTranscriptKey: strings.Repeat("C", 42) + "A=",
		envApplicationDatabaseURL: "postgres://user:hunter2@bad host:notaport/db",
	}}

	code, _, stderr := h.command("", commandServe)

	if code != exitFailure {
		t.Fatalf("exit %d", code)
	}
	if strings.Contains(stderr, "hunter2") {
		t.Errorf("stderr echoes the password: %q", stderr)
	}
}

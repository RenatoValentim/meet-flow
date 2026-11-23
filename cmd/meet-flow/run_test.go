package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestFunctionalServeAnswersRequestsAndStopsCleanly(t *testing.T) {
	h := newHarness(t)
	h.env[envListenAddress] = "127.0.0.1:0"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	outputReader, outputWriter := io.Pipe()
	exit := make(chan int, 1)
	go func() {
		exit <- run(ctx, invocation{
			args: []string{commandServe}, stdin: strings.NewReader(""),
			stdout: outputWriter, stderr: io.Discard, getenv: h.getenv,
		})
	}()

	line, err := bufio.NewReader(outputReader).ReadString('\n')
	if err != nil {
		t.Fatalf("read listening line: %v", err)
	}
	address := strings.TrimSpace(strings.TrimPrefix(line, "listening on "))

	res, err := http.Get(fmt.Sprintf("http://%s/session", address))
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("status %d", res.StatusCode)
	}

	cancel()
	select {
	case code := <-exit:
		if code != exitOK {
			t.Errorf("exit code %d", code)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("serve did not stop")
	}
}

func TestRunRefusesUnknownUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"unknown"}, {commandCreateFirstPlatformAdmin}, {commandCreateFirstPlatformAdmin, "a", "b"}} {
		var stderr strings.Builder
		code := run(context.Background(), invocation{
			args: args, stdin: strings.NewReader(""), stdout: io.Discard, stderr: &stderr,
			getenv: func(string) string { return "" },
		})
		if code != exitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
		if !strings.Contains(stderr.String(), "usage:") {
			t.Errorf("%v: stderr %q", args, stderr.String())
		}
	}
}

func TestRunNamesAMissingSetting(t *testing.T) {
	validKey := base64.StdEncoding.EncodeToString(make([]byte, 32))
	cases := []struct {
		name     string
		args     []string
		env      map[string]string
		mentions string
	}{
		{"migrate without database", []string{commandMigrate}, nil, envDatabaseURL},
		{"serve without address", []string{commandServe}, nil, envListenAddress},
		{"serve without key", []string{commandServe}, map[string]string{envListenAddress: "127.0.0.1:0"}, envSecondFactorKey},
		{"serve without database", []string{commandServe}, map[string]string{envListenAddress: "127.0.0.1:0", envSecondFactorKey: validKey}, envDatabaseURL},
		{"bootstrap without key", []string{commandCreateFirstPlatformAdmin, adminEmail}, nil, envSecondFactorKey},
		{"bootstrap with short key", []string{commandCreateFirstPlatformAdmin, adminEmail},
			map[string]string{envSecondFactorKey: base64.StdEncoding.EncodeToString(make([]byte, 16))}, envSecondFactorKey},
		{"bootstrap with undecodable key", []string{commandCreateFirstPlatformAdmin, adminEmail},
			map[string]string{envSecondFactorKey: "!!!"}, envSecondFactorKey},
		{"bootstrap without database", []string{commandCreateFirstPlatformAdmin, adminEmail},
			map[string]string{envSecondFactorKey: validKey}, envDatabaseURL},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var stderr strings.Builder
			code := run(context.Background(), invocation{
				args: c.args, stdin: strings.NewReader(adminPassword), stdout: io.Discard, stderr: &stderr,
				getenv: func(key string) string { return c.env[key] },
			})
			if code != exitFailure {
				t.Errorf("exit %d", code)
			}
			if !strings.Contains(stderr.String(), c.mentions) {
				t.Errorf("stderr %q does not mention %s", stderr.String(), c.mentions)
			}
		})
	}
}

func TestRunReportsAnUnusableDatabaseSettingWithoutEchoingIt(t *testing.T) {
	var stderr strings.Builder
	code := run(context.Background(), invocation{
		args: []string{commandMigrate}, stdin: strings.NewReader(""), stdout: io.Discard, stderr: &stderr,
		getenv: func(key string) string {
			if key == envDatabaseURL {
				return "postgres://user:hunter2@bad host:notaport/db"
			}
			return ""
		},
	})
	if code != exitFailure {
		t.Errorf("exit %d", code)
	}
	if strings.Contains(stderr.String(), "hunter2") {
		t.Errorf("stderr echoes the password: %s", stderr.String())
	}
}

func TestFunctionalBootstrapExplainsInvalidInput(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		name, email, password, mentions string
	}{
		{"bad email", "not-an-email", adminPassword, "email"},
		{"short password", adminEmail, "short", "8 to 128"},
		{"empty password", adminEmail, "", "8 to 128"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, _, stderr := h.command(c.password+"\n", commandCreateFirstPlatformAdmin, c.email)
			if code != exitFailure {
				t.Errorf("exit %d", code)
			}
			if !strings.Contains(stderr, c.mentions) {
				t.Errorf("stderr %q", stderr)
			}
			if strings.Contains(stderr, adminPassword) {
				t.Error("stderr echoes the password")
			}
		})
	}
}

func TestFunctionalBootstrapKeepsSpacesInsideThePassword(t *testing.T) {
	h := newHarness(t)
	const spaced = "  spaced passphrase  "
	if code, _, stderr := h.command(spaced+"\r\n", commandCreateFirstPlatformAdmin, adminEmail); code != exitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	res := h.request(http.MethodPost, loginPath, "", credentialsBody(t, adminEmail, spaced))
	if res.status != http.StatusOK {
		t.Fatalf("login status %d: %s", res.status, res.body)
	}
}

func TestFunctionalBootstrapAllowsOnlyOneWinnerUnderConcurrency(t *testing.T) {
	h := newHarness(t)
	var group sync.WaitGroup
	var mu sync.Mutex
	winners := 0
	for i := range 4 {
		group.Go(func() {
			var stdout, stderr strings.Builder
			code := run(context.Background(), invocation{
				args:   []string{commandCreateFirstPlatformAdmin, fmt.Sprintf("admin%d@nicfilms.example", i)},
				stdin:  strings.NewReader(adminPassword + "\n"),
				stdout: &stdout, stderr: &stderr, getenv: h.getenv,
			})
			if code == exitOK {
				mu.Lock()
				winners++
				mu.Unlock()
			}
		})
	}
	group.Wait()
	if winners != 1 {
		t.Fatalf("winners = %d, want 1", winners)
	}
}

func TestFunctionalBootstrapReportsAnUnreachableDatabase(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stderr strings.Builder
	code := run(ctx, invocation{
		args: []string{commandCreateFirstPlatformAdmin, adminEmail}, stdin: strings.NewReader(adminPassword + "\n"),
		stdout: io.Discard, stderr: &stderr, getenv: h.getenv,
	})
	if code != exitFailure {
		t.Errorf("exit %d", code)
	}
}

func TestFunctionalServeReportsAPortInUse(t *testing.T) {
	h := newHarness(t)
	h.env[envListenAddress] = strings.TrimPrefix(h.server.URL, "http://")
	code, _, stderr := h.command("", commandServe)
	if code != exitFailure || !strings.Contains(stderr, "listen") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

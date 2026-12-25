package main

import (
	"bytes"
	"context"
	"encoding/base32"
	"encoding/base64"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/RenatoValentim/meet-flow/internal/logging"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/pgtest"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
	"github.com/RenatoValentim/meet-flow/internal/secretbox"
	"github.com/RenatoValentim/meet-flow/internal/totp"
)

const (
	testBaseURL   = "https://meet.example"
	adminEmail    = "first.admin@nicfilms.example"
	adminPassword = "a long enough passphrase"
)

func TestMain(m *testing.M) {
	os.Exit(pgtest.Main(m))
}

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) advance(by time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(by)
}

type syncBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

type harness struct {
	t      *testing.T
	server *httptest.Server
	clock  *testClock
	env    map[string]string
	logs   *syncBuffer
	pool   *pgxpool.Pool
	mail   *capturedMail

	meetings *meetings.Service

	deps handlerDependencies

	audioKey       []byte
	audioDirectory string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	t.Parallel()
	ctx := context.Background()
	key := bytes.Repeat([]byte{42}, secretbox.KeySize)
	h := &harness{
		audioKey:       bytes.Repeat([]byte{7}, secretbox.KeySize),
		audioDirectory: t.TempDir(),
		t:              t,
		clock:          &testClock{now: time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)},
		logs:           &syncBuffer{},
		mail:           &capturedMail{},
		env: map[string]string{
			envDatabaseURL:     pgtest.MigratedDatabase(t),
			envSecondFactorKey: base64.StdEncoding.EncodeToString(key),
			envAudioKey:        base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, secretbox.KeySize)),
			envTranscriptKey:   base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, secretbox.KeySize)),
			envPublicBaseURL:   testBaseURL,
			envSMTPAddress:     "127.0.0.1:1",
			envMailFrom:        "noreply@meet.example",
		},
	}
	h.env[envAudioDirectory] = h.audioDirectory
	if code, _, stderr := h.command("", commandMigrate); code != exitOK {
		t.Fatalf("migrate exited %d: %s", code, stderr)
	}

	pool, err := pgxpool.New(ctx, h.env[envDatabaseURL])
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	h.pool = pool

	h.env[envApplicationDatabaseURL] = pgtest.MemberLogin(t, h.env[envDatabaseURL], postgres.ApplicationRole)
	applicationPool, err := pgxpool.New(ctx, h.env[envApplicationDatabaseURL])
	if err != nil {
		t.Fatalf("open application pool: %v", err)
	}
	t.Cleanup(applicationPool.Close)

	h.deps = handlerDependencies{
		pool:            applicationPool,
		secondFactorKey: key,
		clock:           h.clock,
		logger:          slog.New(logging.NewHandler(h.logs)),
		baseURL:         testBaseURL,
		mailer:          h.mail,
		audio:           audioSettings{key: h.audioKey, directory: h.audioDirectory},
		transcriptKey:   bytes.Repeat([]byte{9}, secretbox.KeySize),
	}
	h.serve(ctx)
	return h
}

func (h *harness) serve(ctx context.Context) {
	h.t.Helper()
	handler, err := newHandler(ctx, h.deps)
	if err != nil {
		h.t.Fatalf("new handler: %v", err)
	}
	if h.meetings, err = newMeetingService(h.deps, postgres.NewStore(h.deps.pool)); err != nil {
		h.t.Fatalf("new meeting service: %v", err)
	}
	h.server = httptest.NewServer(handler)
	h.t.Cleanup(h.server.Close)
}

func (h *harness) getenv(key string) string {
	return h.env[key]
}

func (h *harness) command(stdin string, args ...string) (int, string, string) {
	h.t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), invocation{
		args:   args,
		stdin:  strings.NewReader(stdin),
		stdout: &stdout,
		stderr: &stderr,
		getenv: h.getenv,
	})
	return code, stdout.String(), stderr.String()
}

func (h *harness) createFirstAdmin() []byte {
	h.t.Helper()
	code, stdout, stderr := h.command(adminPassword+"\n", commandCreateFirstPlatformAdmin, adminEmail)
	if code != exitOK {
		h.t.Fatalf("create first admin exited %d: %s", code, stderr)
	}
	return secretFromOutput(h.t, stdout)
}

func secretFromOutput(t *testing.T, stdout string) []byte {
	t.Helper()
	for line := range strings.Lines(stdout) {
		if !strings.HasPrefix(line, "otpauth://") {
			continue
		}
		parsed, err := url.Parse(strings.TrimSpace(line))
		if err != nil {
			t.Fatalf("parse provisioning uri: %v", err)
		}
		secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(parsed.Query().Get("secret"))
		if err != nil {
			t.Fatalf("decode secret: %v", err)
		}
		return secret
	}
	t.Fatalf("no provisioning uri in output: %s", stdout)
	return nil
}

func (h *harness) code(secret []byte) string {
	return totp.Code(secret, totp.StepAt(h.clock.Now()))
}

func (h *harness) expireAudio(t *testing.T) meetings.ExpiryResult {
	t.Helper()
	result, err := h.meetings.ExpireAudio(context.Background())
	if err != nil || len(result.Failures) != 0 {
		t.Fatalf("expire audio: %+v (%v)", result, err)
	}
	return result
}

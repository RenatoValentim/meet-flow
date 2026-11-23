package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

const trickleInterval = 500 * time.Millisecond

func startServing(t *testing.T, h *harness) string {
	t.Helper()
	h.env[envListenAddress] = "127.0.0.1:0"
	ctx, cancel := context.WithCancel(context.Background())
	outputReader, outputWriter := io.Pipe()
	exit := make(chan int, 1)
	go func() {
		exit <- run(ctx, invocation{
			args: []string{commandServe}, stdin: strings.NewReader(""),
			stdout: outputWriter, stderr: io.Discard, getenv: h.getenv,
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-exit:
		case <-time.After(15 * time.Second):
			t.Error("serve did not stop")
		}
	})
	line, err := bufio.NewReader(outputReader).ReadString('\n')
	if err != nil {
		t.Fatalf("read listening line: %v", err)
	}
	return strings.TrimSpace(strings.TrimPrefix(line, "listening on "))
}

func dial(t *testing.T, address string) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout(networkTCP, address, 5*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func send(t *testing.T, conn net.Conn, text string) {
	t.Helper()
	if _, err := conn.Write([]byte(text)); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func trickle(t *testing.T, conn net.Conn) {
	t.Helper()
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go func() {
		ticker := time.NewTicker(trickleInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if _, err := conn.Write([]byte("a")); err != nil {
					return
				}
			}
		}
	}()
}

func readUntilClosed(t *testing.T, conn net.Conn, reader io.Reader, patience time.Duration) string {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(patience)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}
	received, err := io.ReadAll(reader)
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		t.Fatalf("the server kept the connection open for %s", patience)
	}
	return string(received)
}

func assertWithin(t *testing.T, elapsed, earliest, latest time.Duration) {
	t.Helper()
	if elapsed < earliest || elapsed > latest {
		t.Errorf("took %s, want between %s and %s", elapsed, earliest, latest)
	}
}

func TestFunctionalSlowHeadersAreCutOffAtFiveSeconds(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	conn := dial(t, startServing(t, h))
	started := time.Now()

	send(t, conn, "POST /login HTTP/1.1\r\nHost: meet-flow.example\r\nX-Slow: ")
	trickle(t, conn)
	readUntilClosed(t, conn, conn, 15*time.Second)

	assertWithin(t, time.Since(started), 4500*time.Millisecond, 8*time.Second)
}

func TestFunctionalSlowBodyIsCutOffAtTenSeconds(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	conn := dial(t, startServing(t, h))
	started := time.Now()

	send(t, conn, "POST /login HTTP/1.1\r\nHost: meet-flow.example\r\nContent-Length: 1000\r\n\r\n"+`{"email":"`)
	trickle(t, conn)
	response := readUntilClosed(t, conn, conn, 20*time.Second)

	assertWithin(t, time.Since(started), 9500*time.Millisecond, 13*time.Second)
	if !strings.HasPrefix(response, "HTTP/1.1 400") {
		t.Errorf("response = %q", response)
	}
}

func TestFunctionalSlowClientThatStopsReadingIsCutOffAtTwentySeconds(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the real write timeout")
	}
	t.Parallel()
	finished := make(chan time.Duration, 1)
	server := newServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		started := time.Now()
		chunk := make([]byte, 64<<10)
		for {
			if _, err := w.Write(chunk); err != nil {
				finished <- time.Since(started)
				return
			}
		}
	}), slog.DiscardHandler)
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), networkTCP, "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })

	conn := dial(t, listener.Addr().String())
	send(t, conn, "GET / HTTP/1.1\r\nHost: meet-flow.example\r\n\r\n")

	select {
	case elapsed := <-finished:
		assertWithin(t, elapsed, 19*time.Second, 25*time.Second)
	case <-time.After(35 * time.Second):
		t.Fatal("the server kept writing to a client that stopped reading")
	}
}

func TestFunctionalSlowIdleConnectionIsClosedAfterSixtySeconds(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	conn := dial(t, startServing(t, h))
	reader := bufio.NewReader(conn)

	send(t, conn, "GET /session HTTP/1.1\r\nHost: meet-flow.example\r\n\r\n")
	response, err := http.ReadResponse(reader, &http.Request{Method: http.MethodGet})
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		t.Fatalf("read body: %v", err)
	}
	_ = response.Body.Close()
	idleSince := time.Now()

	readUntilClosed(t, conn, reader, 70*time.Second)

	assertWithin(t, time.Since(idleSince), 58*time.Second, 66*time.Second)
}

func TestFunctionalOversizedHeadersAreRefused(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	address := startServing(t, h)

	status := func(headerBytes int) int {
		request, err := http.NewRequest(http.MethodGet, "http://"+address+sessionPath, http.NoBody)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		request.Header.Set("X-Padding", strings.Repeat("a", headerBytes))
		response, err := http.DefaultTransport.RoundTrip(request)
		if err != nil {
			t.Fatalf("round trip: %v", err)
		}
		defer func() { _ = response.Body.Close() }()
		return response.StatusCode
	}

	if got := status(8 << 10); got != http.StatusUnauthorized {
		t.Errorf("8 KiB of headers: status %d", got)
	}
	if got := status(32 << 10); got != http.StatusRequestHeaderFieldsTooLarge {
		t.Errorf("32 KiB of headers: status %d", got)
	}
}

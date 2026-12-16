package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/smtp"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/RenatoValentim/meet-flow/internal/logging"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
	"github.com/RenatoValentim/meet-flow/internal/smtpmail"
)

const (
	networkTCP        = "tcp"
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 20 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
	maxHeaderBytes    = 16 << 10
)

type serveSettings struct {
	address string
	key     []byte
	baseURL string
	mail    smtpmail.Config
	audio   audioSettings
}

func readServeSettings(getenv func(string) string) (serveSettings, error) {
	var settings serveSettings
	var err error
	if settings.address, err = requireSetting(getenv, envListenAddress); err != nil {
		return serveSettings{}, err
	}
	if settings.key, err = secondFactorKey(getenv); err != nil {
		return serveSettings{}, err
	}
	if settings.baseURL, err = publicBaseURL(getenv); err != nil {
		return serveSettings{}, err
	}
	if settings.mail, err = mailConfig(getenv); err != nil {
		return serveSettings{}, err
	}
	if settings.audio, err = audioConfig(getenv); err != nil {
		return serveSettings{}, err
	}
	return settings, nil
}

func serve(ctx context.Context, inv invocation) error {
	settings, err := readServeSettings(inv.getenv)
	if err != nil {
		return err
	}
	pool, err := openApplicationPool(ctx, inv.getenv)
	if err != nil {
		return err
	}
	defer pool.Close()

	logHandler := logging.NewHandler(inv.stderr)
	dependencies := servedDependencies(inv, pool, settings, logHandler)
	handler, err := newHandler(ctx, dependencies)
	if err != nil {
		return err
	}
	stopAutoStop, err := startAutoStop(ctx, dependencies, postgres.NewStore(pool))
	if err != nil {
		return err
	}
	defer stopAutoStop()
	stopExpiry, err := startAudioExpiry(ctx, dependencies)
	if err != nil {
		return err
	}
	defer stopExpiry()
	listener, err := (&net.ListenConfig{}).Listen(ctx, networkTCP, settings.address)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	_, _ = fmt.Fprintf(inv.stdout, "listening on %s\n", listener.Addr())
	return serveUntilDone(ctx, newServer(handler, logHandler), listener)
}

func newServer(handler http.Handler, logHandler slog.Handler) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(logHandler, slog.LevelError),
	}
}

func serveUntilDone(ctx context.Context, server *http.Server, listener net.Listener) error {
	failed := make(chan error, 1)
	go func() {
		failed <- server.Serve(listener)
	}()

	select {
	case err := <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		return fmt.Errorf("shut down: %w", err)
	}
	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

func servedDependencies(inv invocation, pool *pgxpool.Pool, settings serveSettings, logHandler slog.Handler) handlerDependencies {
	logger := slog.New(logHandler)
	return handlerDependencies{
		pool: pool, secondFactorKey: settings.key, clock: systemClock{}, logger: logger, baseURL: settings.baseURL,
		mailer:       backgroundMailer{mailer: smtpmail.New(settings.mail, smtp.SendMail), logger: logger},
		trustedProxy: inv.getenv(envTrustedProxy), audio: settings.audio,
	}
}

func startAutoStop(ctx context.Context, deps handlerDependencies, store *postgres.Store) (func(), error) {
	stopper, err := newMeetingService(deps, store)
	if err != nil {
		return nil, err
	}
	running, cancel := context.WithCancel(ctx)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		runAutoStop(running, stopper, autoStopInterval, deps.logger)
	}()
	return func() {
		cancel()
		<-stopped
	}, nil
}

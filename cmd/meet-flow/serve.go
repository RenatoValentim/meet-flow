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

func serve(ctx context.Context, inv invocation) error {
	address, err := requireSetting(inv.getenv, envListenAddress)
	if err != nil {
		return err
	}
	key, err := secondFactorKey(inv.getenv)
	if err != nil {
		return err
	}
	baseURL, err := publicBaseURL(inv.getenv)
	if err != nil {
		return err
	}
	mail, err := mailConfig(inv.getenv)
	if err != nil {
		return err
	}
	pool, err := openApplicationPool(ctx, inv.getenv)
	if err != nil {
		return err
	}
	defer pool.Close()

	logHandler := logging.NewHandler(inv.stderr)
	handler, err := newHandler(ctx, servedDependencies(inv, pool, key, baseURL, mail, logHandler))
	if err != nil {
		return err
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, networkTCP, address)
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

func servedDependencies(
	inv invocation, pool *pgxpool.Pool, key []byte, baseURL string, mail smtpmail.Config, logHandler slog.Handler,
) handlerDependencies {
	logger := slog.New(logHandler)
	return handlerDependencies{
		pool: pool, secondFactorKey: key, clock: systemClock{}, logger: logger, baseURL: baseURL,
		mailer:       backgroundMailer{mailer: smtpmail.New(mail, smtp.SendMail), logger: logger},
		trustedProxy: inv.getenv(envTrustedProxy),
	}
}

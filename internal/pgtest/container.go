package pgtest

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	dockerCommand     = "docker"
	postgresImage     = "postgres:18-alpine"
	containerPort     = "5432/tcp"
	superuser         = "postgres"
	superuserPassword = "disposable"
	adminDatabase     = "postgres"
	databaseScheme    = "postgres"
	sslModeParameter  = "sslmode"
	sslModeDisabled   = "disable"
	settingFlag       = "-c"
	maxLifetime       = "1800"
	readyTimeout      = 60 * time.Second
	readyPollInterval = 100 * time.Millisecond
)

type container struct {
	id       string
	adminDSN string
}

func startContainer(ctx context.Context) (container, error) {
	output, err := exec.CommandContext(ctx, dockerCommand, runArguments()...).Output()
	if err != nil {
		return container{}, fmt.Errorf("start postgres container: %w", describeExit(err))
	}
	started := container{id: strings.TrimSpace(string(output))}

	address, err := started.publishedAddress(ctx)
	if err != nil {
		started.remove(ctx)
		return container{}, err
	}
	started.adminDSN = adminDSN(address)

	if err := waitUntilReady(ctx, started.adminDSN); err != nil {
		started.remove(ctx)
		return container{}, err
	}
	return started, nil
}

func runArguments() []string {
	return []string{
		"run", "--rm", "--detach",
		"--env", "POSTGRES_PASSWORD=" + superuserPassword,
		"--publish", "127.0.0.1::5432",
		"--tmpfs", "/var/lib/postgresql",
		"--entrypoint", "timeout",
		postgresImage, maxLifetime,
		"docker-entrypoint.sh", "postgres",
		settingFlag, "fsync=off",
		settingFlag, "synchronous_commit=off",
		settingFlag, "full_page_writes=off",
		settingFlag, "max_connections=300",
	}
}

func (c container) publishedAddress(ctx context.Context) (string, error) {
	output, err := exec.CommandContext(ctx, dockerCommand, "port", c.id, containerPort).Output()
	if err != nil {
		return "", fmt.Errorf("read published port: %w", describeExit(err))
	}
	address, _, _ := strings.Cut(strings.TrimSpace(string(output)), "\n")
	return address, nil
}

func (c container) remove(ctx context.Context) {
	if err := exec.CommandContext(ctx, dockerCommand, "rm", "--force", c.id).Run(); err != nil {
		fmt.Printf("pgtest: remove container %s: %v\n", c.id, err)
	}
}

func adminDSN(address string) string {
	dsn := url.URL{
		Scheme:   databaseScheme,
		User:     url.UserPassword(superuser, superuserPassword),
		Host:     address,
		Path:     adminDatabase,
		RawQuery: url.Values{sslModeParameter: {sslModeDisabled}}.Encode(),
	}
	return dsn.String()
}

func waitUntilReady(ctx context.Context, dsn string) error {
	deadline, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()

	ticker := time.NewTicker(readyPollInterval)
	defer ticker.Stop()

	for {
		conn, err := pgx.Connect(deadline, dsn)
		if err == nil {
			return conn.Close(deadline)
		}
		select {
		case <-deadline.Done():
			return fmt.Errorf("postgres not ready: %w", err)
		case <-ticker.C:
		}
	}
}

func describeExit(err error) error {
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exitError.Stderr)))
	}
	return err
}

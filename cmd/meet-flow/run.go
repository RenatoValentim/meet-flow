package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

const (
	commandServe                    = "serve"
	commandMigrate                  = "migrate"
	commandCreateFirstPlatformAdmin = "create-first-platform-admin"

	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2

	usage = "usage: meet-flow serve | migrate | create-first-platform-admin <email> (password on stdin)"
)

var errUsage = errors.New(usage)

type invocation struct {
	args   []string
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	getenv func(string) string
}

func run(ctx context.Context, inv invocation) int {
	err := dispatch(ctx, inv)
	if err == nil {
		return exitOK
	}
	_, _ = fmt.Fprintln(inv.stderr, err)
	if errors.Is(err, errUsage) {
		return exitUsage
	}
	return exitFailure
}

func dispatch(ctx context.Context, inv invocation) error {
	if len(inv.args) == 0 {
		return errUsage
	}
	switch inv.args[0] {
	case commandServe:
		return serve(ctx, inv)
	case commandMigrate:
		return migrate(ctx, inv)
	case commandCreateFirstPlatformAdmin:
		return createFirstPlatformAdmin(ctx, inv)
	default:
		return errUsage
	}
}

func migrate(ctx context.Context, inv invocation) error {
	pool, err := openPool(ctx, inv.getenv)
	if err != nil {
		return err
	}
	defer pool.Close()
	return postgres.Migrate(ctx, pool)
}

func openPool(ctx context.Context, getenv func(string) string) (*pgxpool.Pool, error) {
	return openPoolFrom(ctx, getenv, envDatabaseURL)
}

func openPoolFrom(ctx context.Context, getenv func(string) string, setting string) (*pgxpool.Pool, error) {
	databaseURL, err := requireSetting(getenv, setting)
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, errors.New("the database connection setting could not be used")
	}
	return pool, nil
}

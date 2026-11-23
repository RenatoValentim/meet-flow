package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/RenatoValentim/meet-flow/internal/postgres"
)

var errApplicationRoleNotRestricted = errors.New(envApplicationDatabaseURL +
	" must connect as a restricted login that belongs to " + postgres.ApplicationRole +
	", not as the schema owner. Create that login, then start again")

func openApplicationPool(ctx context.Context, getenv func(string) string) (*pgxpool.Pool, error) {
	pool, err := openPoolFrom(ctx, getenv, envApplicationDatabaseURL)
	if err != nil {
		return nil, err
	}
	err = postgres.RequireRestrictedConnection(ctx, pool)
	if err == nil {
		return pool, nil
	}
	pool.Close()
	if errors.Is(err, postgres.ErrConnectionNotRestricted) {
		return nil, errApplicationRoleNotRestricted
	}
	return nil, fmt.Errorf("check %s: %w", envApplicationDatabaseURL, err)
}

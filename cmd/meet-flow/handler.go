package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/RenatoValentim/meet-flow/internal/httpapi"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/passwordhash"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
	"github.com/RenatoValentim/meet-flow/internal/secretbox"
)

const maxConcurrentPasswordHashes = 2

type systemClock struct{}

func (systemClock) Now() time.Time {
	return time.Now()
}

type handlerDependencies struct {
	pool            *pgxpool.Pool
	secondFactorKey []byte
	clock           identity.Clock
	logger          *slog.Logger
}

func newHandler(ctx context.Context, deps handlerDependencies) (http.Handler, error) {
	box, err := secretbox.New(deps.secondFactorKey, rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("create secret box: %w", err)
	}
	store := postgres.NewStore(deps.pool)
	service, err := identity.NewService(ctx, identity.Dependencies{
		Clock:       deps.clock,
		Randomness:  rand.Reader,
		Hasher:      passwordhash.New(maxConcurrentPasswordHashes, rand.Reader),
		Secrets:     box,
		Credentials: store,
		Attempts:    store,
		Sessions:    store,
	})
	if err != nil {
		return nil, fmt.Errorf("create identity service: %w", err)
	}
	organizationService := organizations.NewService(organizations.Dependencies{
		Clock:      deps.clock,
		Randomness: rand.Reader,
		Admins:     store,
		Store:      store,
	})
	return httpapi.NewHandler(service, organizationService, deps.logger), nil
}

package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/passwordhash"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
	"github.com/RenatoValentim/meet-flow/internal/secretbox"
)

const (
	bootstrapHashSlots = 1
	maxPasswordLine    = 1 << 12
	lineEnding         = "\r\n"
	enrollmentNotice   = "First Platform Admin created. Add this to their authenticator app now; it is not shown again:\n%s\n"
)

func createFirstPlatformAdmin(ctx context.Context, inv invocation) error {
	if len(inv.args) != 2 {
		return errUsage
	}
	key, err := secondFactorKey(inv.getenv)
	if err != nil {
		return err
	}
	box, err := secretbox.New(key, rand.Reader)
	if err != nil {
		return fmt.Errorf("create secret box: %w", err)
	}
	password, err := readPassword(inv.stdin)
	if err != nil {
		return err
	}
	pool, err := openPool(ctx, inv.getenv)
	if err != nil {
		return err
	}
	defer pool.Close()

	uri, err := identity.CreateFirstPlatformAdmin(ctx, identity.FirstPlatformAdminDependencies{
		Randomness: rand.Reader,
		Hasher:     passwordhash.New(bootstrapHashSlots, rand.Reader),
		Secrets:    box,
		Admins:     postgres.NewStore(pool),
	}, inv.args[1], password)
	if err != nil {
		return describeBootstrapFailure(err)
	}
	if _, err := fmt.Fprintf(inv.stdout, enrollmentNotice, uri); err != nil {
		return fmt.Errorf("show authenticator enrollment: %w", err)
	}
	return nil
}

func readPassword(stdin io.Reader) (string, error) {
	line, err := bufio.NewReaderSize(io.LimitReader(stdin, maxPasswordLine), maxPasswordLine).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read password from stdin: %w", err)
	}
	return strings.TrimRight(line, lineEnding), nil
}

func describeBootstrapFailure(err error) error {
	switch {
	case errors.Is(err, identity.ErrPlatformAdminExists):
		return errors.New("a Platform Admin already exists, so this procedure cannot run again")
	case errors.Is(err, identity.ErrInvalidEmail):
		return errors.New("the email is not a valid address; pass one bare address")
	case errors.Is(err, identity.ErrInvalidPassword):
		return errors.New("the password must have 8 to 128 characters; send it on stdin")
	default:
		return fmt.Errorf("create first platform admin: %w", err)
	}
}

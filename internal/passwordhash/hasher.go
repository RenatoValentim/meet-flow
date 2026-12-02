// Package passwordhash hashes and verifies passwords with Argon2id under a concurrency limit.
package passwordhash

import (
	"context"
	"crypto/subtle"
	"fmt"
	"io"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

const (
	saltLength  = 16
	keyLength   = 32
	maxSlotWait = 5 * time.Second
)

// Hasher hashes and verifies passwords, running at most a fixed number of hashes at once.
type Hasher struct {
	slots      chan struct{}
	randomness io.Reader
}

// New returns a Hasher that runs at most maxConcurrent hashes at once and draws salts from
// randomness.
func New(maxConcurrent int, randomness io.Reader) *Hasher {
	return &Hasher{slots: make(chan struct{}, maxConcurrent), randomness: randomness}
}

// Hash returns the encoded Argon2id hash of password with a new salt. It returns identity.ErrBusy
// when no hashing slot frees up in time.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := io.ReadFull(h.randomness, salt); err != nil {
		return "", fmt.Errorf("read salt: %w", err)
	}
	release, err := h.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()

	used := currentParameters()
	key := argon2.IDKey([]byte(password), salt, used.iterations, used.memoryKiB, used.threads, keyLength)
	return encode(used, salt, key), nil
}

// Verify reports whether password matches encoded, using the parameters stored in encoded. It
// returns ErrMalformedHash for an unreadable hash and identity.ErrBusy when no slot frees up.
func (h *Hasher) Verify(ctx context.Context, encoded, password string) (bool, error) {
	stored, err := decode(encoded)
	if err != nil {
		return false, err
	}
	release, err := h.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()

	key := argon2.IDKey(
		[]byte(password), stored.salt,
		stored.parameters.iterations, stored.parameters.memoryKiB, stored.parameters.threads,
		uint32(len(stored.key)),
	)
	return subtle.ConstantTimeCompare(key, stored.key) == 1, nil
}

func (h *Hasher) acquire(ctx context.Context) (func(), error) {
	waiting, cancel := context.WithTimeout(ctx, maxSlotWait)
	defer cancel()

	select {
	case h.slots <- struct{}{}:
		return func() { <-h.slots }, nil
	case <-waiting.Done():
		return nil, fmt.Errorf("wait for hashing slot: %w", identity.ErrBusy)
	}
}

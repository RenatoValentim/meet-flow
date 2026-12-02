package passwordhash

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func TestHashUsesTheApprovedArgon2idParameters(t *testing.T) {
	encoded, err := New(1, rand.Reader).Hash(context.Background(), "correct horse")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("encoded = %s", encoded)
	}
	if strings.Contains(encoded, "correct horse") {
		t.Error("encoded hash contains the password")
	}
}

func TestVerifyAcceptsOnlyTheOriginalPassword(t *testing.T) {
	hasher := New(1, rand.Reader)
	ctx := context.Background()
	encoded, err := hasher.Hash(ctx, "correct horse")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	matches, err := hasher.Verify(ctx, encoded, "correct horse")
	if err != nil || !matches {
		t.Errorf("right password: matches %v, error %v", matches, err)
	}
	matches, err = hasher.Verify(ctx, encoded, "wrong horse")
	if err != nil || matches {
		t.Errorf("wrong password: matches %v, error %v", matches, err)
	}
}

func TestVerifyHonorsParametersStoredInTheHash(t *testing.T) {
	older := parameters{memoryKiB: 8192, iterations: 1, threads: 1}
	salt := []byte("sixteen byte slt")
	key := argon2.IDKey([]byte("password"), salt, older.iterations, older.memoryKiB, older.threads, keyLength)
	encoded := encode(older, salt, key)

	matches, err := New(1, rand.Reader).Verify(context.Background(), encoded, "password")
	if err != nil || !matches {
		t.Fatalf("matches %v, error %v", matches, err)
	}
}

func TestVerifyRefusesMalformedHashes(t *testing.T) {
	malformed := []string{
		"",
		"not-a-hash",
		"$bcrypt$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=18$m=19456,t=2,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=x,t=2,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=0,t=2,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=19456,t=0,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=19456,t=2,p=0$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=19456,t=2,p=1$!!!$aGFzaA",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$!!!",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$",
	}
	hasher := New(1, rand.Reader)
	for _, encoded := range malformed {
		_, err := hasher.Verify(context.Background(), encoded, "password")
		if !errors.Is(err, ErrMalformedHash) {
			t.Errorf("%q: error = %v", encoded, err)
		}
	}
}

func TestHashingWaitsForAFreeSlotAndReportsBusy(t *testing.T) {
	hasher := New(1, rand.Reader)
	hasher.slots <- struct{}{}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := hasher.Hash(ctx, "password"); !errors.Is(err, identity.ErrBusy) {
		t.Errorf("hash with no free slot: error = %v", err)
	}
	if _, err := hasher.Verify(ctx, "$argon2id$v=19$m=8,t=1,p=1$c2FsdA$aGFzaA", "password"); !errors.Is(err, identity.ErrBusy) {
		t.Errorf("verify with no free slot: error = %v", err)
	}

	<-hasher.slots
	if _, err := hasher.Hash(context.Background(), "password"); err != nil {
		t.Errorf("hash after the slot was freed: %v", err)
	}
}

func TestVerifyAcceptsCostsUpToTheLimits(t *testing.T) {
	salt := []byte("sixteen byte slt")
	for name, limit := range map[string]parameters{
		"iterations": {memoryKiB: 64, iterations: 64, threads: 1},
		"threads":    {memoryKiB: 128, iterations: 1, threads: 16},
	} {
		key := argon2.IDKey([]byte("password"), salt, limit.iterations, limit.memoryKiB, limit.threads, keyLength)
		matches, err := New(1, rand.Reader).Verify(context.Background(), encode(limit, salt, key), "password")
		if err != nil || !matches {
			t.Errorf("%s at the limit: matches %v, error %v", name, matches, err)
		}
	}
}

func TestDecodeAcceptsTheMemoryLimitWithoutAllocatingIt(t *testing.T) {
	const atLimit = "$argon2id$v=19$m=2097152,t=1,p=1$c2FsdA$aGFzaA"
	stored, err := decode(atLimit)
	if err != nil || stored.parameters.memoryKiB != 2097152 {
		t.Errorf("memory at the limit: %+v, error %v", stored.parameters, err)
	}
}

func TestVerifyRefusesCostsAboveTheLimits(t *testing.T) {
	aboveLimits := []string{
		"$argon2id$v=19$m=2097153,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=64,t=65,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=136,t=1,p=17$c2FsdA$aGFzaA",
	}
	hasher := New(1, rand.Reader)
	for _, encoded := range aboveLimits {
		if _, err := hasher.Verify(context.Background(), encoded, "password"); !errors.Is(err, ErrMalformedHash) {
			t.Errorf("%q: error = %v", encoded, err)
		}
	}
}

func TestConcurrentHashesQueueForTheOnlySlot(t *testing.T) {
	hasher := New(1, rand.Reader)
	var group sync.WaitGroup
	failures := make(chan error, 4)
	for range 4 {
		group.Go(func() {
			if _, err := hasher.Hash(context.Background(), "password"); err != nil {
				failures <- err
			}
		})
	}
	group.Wait()
	close(failures)
	for err := range failures {
		t.Errorf("queued hash: %v", err)
	}
}

type brokenRandomness struct{}

func (brokenRandomness) Read([]byte) (int, error) {
	return 0, errors.New("no entropy")
}

func TestHashReportsBrokenRandomness(t *testing.T) {
	if _, err := New(1, brokenRandomness{}).Hash(context.Background(), "password"); err == nil {
		t.Error("hash succeeded without randomness")
	}
}

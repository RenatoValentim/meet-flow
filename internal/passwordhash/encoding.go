package passwordhash

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	algorithmName    = "argon2id"
	encodedFormat    = "$%s$v=%d$m=%d,t=%d,p=%d$%s$%s"
	versionFormat    = "v=%d"
	parametersFormat = "m=%d,t=%d,p=%d"
	fieldSeparator   = "$"
	encodedFields    = 6
	maxMemoryKiB     = 1 << 21
	maxIterations    = 64
	maxThreads       = 16
)

// ErrMalformedHash means a stored value is not a readable Argon2id hash.
var ErrMalformedHash = errors.New("malformed password hash")

type parameters struct {
	memoryKiB  uint32
	iterations uint32
	threads    uint8
}

type storedHash struct {
	parameters parameters
	salt       []byte
	key        []byte
}

func currentParameters() parameters {
	return parameters{memoryKiB: 19 * 1024, iterations: 2, threads: 1}
}

func encode(used parameters, salt, key []byte) string {
	return fmt.Sprintf(encodedFormat, algorithmName, argon2.Version,
		used.memoryKiB, used.iterations, used.threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key))
}

func decode(encoded string) (storedHash, error) {
	fields := strings.Split(encoded, fieldSeparator)
	if len(fields) != encodedFields || fields[1] != algorithmName {
		return storedHash{}, ErrMalformedHash
	}
	var version int
	if _, err := fmt.Sscanf(fields[2], versionFormat, &version); err != nil || version != argon2.Version {
		return storedHash{}, ErrMalformedHash
	}
	var used parameters
	if _, err := fmt.Sscanf(fields[3], parametersFormat, &used.memoryKiB, &used.iterations, &used.threads); err != nil {
		return storedHash{}, ErrMalformedHash
	}
	if !used.valid() {
		return storedHash{}, ErrMalformedHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(fields[4])
	if err != nil {
		return storedHash{}, ErrMalformedHash
	}
	key, err := base64.RawStdEncoding.DecodeString(fields[5])
	if err != nil || len(key) == 0 {
		return storedHash{}, ErrMalformedHash
	}
	return storedHash{parameters: used, salt: salt, key: key}, nil
}

func (p parameters) valid() bool {
	return p.memoryKiB > 0 && p.memoryKiB <= maxMemoryKiB &&
		p.iterations > 0 && p.iterations <= maxIterations &&
		p.threads > 0 && p.threads <= maxThreads
}

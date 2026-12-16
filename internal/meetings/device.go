package meetings

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"io"
)

const deviceSecretBytes = 32

// DeviceSecretHash is the SHA-256 of a recording device secret. The platform keeps only the hash.
type DeviceSecretHash [sha256.Size]byte

// HashDeviceSecret returns the hash of secret as the platform keeps it.
func HashDeviceSecret(secret string) DeviceSecretHash {
	return sha256.Sum256([]byte(secret))
}

func (h DeviceSecretHash) matches(secret string) bool {
	presented := HashDeviceSecret(secret)
	return subtle.ConstantTimeCompare(h[:], presented[:]) == 1
}

func newDeviceSecret(randomness io.Reader) (string, error) {
	raw := make([]byte, deviceSecretBytes)
	if _, err := io.ReadFull(randomness, raw); err != nil {
		return "", fmt.Errorf("generate device secret: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

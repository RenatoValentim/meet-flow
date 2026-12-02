package identity

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

const tokenBytes = 32

var errMalformedToken = errors.New("malformed token")

// Token is an opaque 256-bit bearer credential in its canonical text form.
type Token string

// TokenHash is the only form of a Token that is stored.
type TokenHash [sha256.Size]byte

// ParseToken returns raw as a Token, or an error unless raw is the canonical encoding of 256 bits.
func ParseToken(raw string) (Token, error) {
	decoded, err := tokenEncoding().DecodeString(raw)
	if err != nil || len(decoded) != tokenBytes || tokenEncoding().EncodeToString(decoded) != raw {
		return "", errMalformedToken
	}
	return Token(raw), nil
}

// Hash returns the SHA-256 hash of the token.
func (t Token) Hash() TokenHash {
	return sha256.Sum256([]byte(t))
}

// GenerateToken returns a new random Token read from randomness.
func GenerateToken(randomness io.Reader) (Token, error) {
	raw := make([]byte, tokenBytes)
	if _, err := io.ReadFull(randomness, raw); err != nil {
		return "", fmt.Errorf("read token: %w", err)
	}
	return Token(tokenEncoding().EncodeToString(raw)), nil
}

func tokenEncoding() *base64.Encoding {
	return base64.RawURLEncoding.Strict()
}

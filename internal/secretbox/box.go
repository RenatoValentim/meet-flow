// Package secretbox encrypts small secrets at rest with AES-256-GCM.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"
	"io"
)

// KeySize is the required key length in bytes.
const KeySize = 32

var (
	// ErrInvalidKey means the key does not have KeySize bytes.
	ErrInvalidKey = errors.New("invalid secretbox key")
	// ErrCannotOpen means the value was altered, or sealed with another key or owner.
	ErrCannotOpen = errors.New("cannot open sealed value")
)

// Box seals and opens secrets with one key.
type Box struct {
	aead       cipher.AEAD
	randomness io.Reader
}

// New returns a Box for a key of KeySize bytes, drawing nonces from randomness. It returns
// ErrInvalidKey for any other key length.
func New(key []byte, randomness io.Reader) (*Box, error) {
	if len(key) != KeySize {
		return nil, ErrInvalidKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create aead: %w", err)
	}
	return &Box{aead: aead, randomness: randomness}, nil
}

// Seal encrypts plaintext and binds it to owner, so it opens only for that same owner.
func (b *Box) Seal(plaintext, owner []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := io.ReadFull(b.randomness, nonce); err != nil {
		return nil, fmt.Errorf("read nonce: %w", err)
	}
	return b.aead.Seal(nonce, nonce, plaintext, owner), nil
}

// Open decrypts a value sealed for owner. It returns ErrCannotOpen if the value was altered or was
// sealed with another key or owner.
func (b *Box) Open(sealed, owner []byte) ([]byte, error) {
	if len(sealed) < b.aead.NonceSize() {
		return nil, ErrCannotOpen
	}
	nonce, ciphertext := sealed[:b.aead.NonceSize()], sealed[b.aead.NonceSize():]
	plaintext, err := b.aead.Open(nil, nonce, ciphertext, owner)
	if err != nil {
		return nil, ErrCannotOpen
	}
	return plaintext, nil
}

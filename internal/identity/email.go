package identity

import (
	"net/mail"
	"strings"
)

const maxEmailLength = 254

// Email is a normalized login email address.
type Email string

// ParseEmail trims and lowercases raw and returns it as an Email. It returns ErrInvalidEmail unless
// raw is one bare address of at most 254 characters.
func ParseEmail(raw string) (Email, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if normalized == "" || len(normalized) > maxEmailLength {
		return "", ErrInvalidEmail
	}
	address, err := mail.ParseAddress(normalized)
	if err != nil || address.Address != normalized {
		return "", ErrInvalidEmail
	}
	return Email(normalized), nil
}

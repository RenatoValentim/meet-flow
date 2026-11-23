package identity

import "unicode/utf8"

const (
	minPasswordLength = 8
	maxPasswordLength = 128
)

// ValidatePassword returns ErrInvalidPassword unless password has 8 to 128 characters.
func ValidatePassword(password string) error {
	length := utf8.RuneCountInString(password)
	if length < minPasswordLength || length > maxPasswordLength {
		return ErrInvalidPassword
	}
	return nil
}

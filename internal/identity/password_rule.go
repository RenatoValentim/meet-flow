package identity

import (
	"errors"
	"unicode/utf8"
)

const (
	minPasswordLength = 8
	maxPasswordLength = 128
)

// ValidatePassword returns an error matching ErrInvalidPassword, and ErrPasswordTooShort or
// ErrPasswordTooLong, unless password has 8 to 128 characters.
func ValidatePassword(password string) error {
	length := utf8.RuneCountInString(password)
	if length < minPasswordLength {
		return errors.Join(ErrInvalidPassword, ErrPasswordTooShort)
	}
	if length > maxPasswordLength {
		return errors.Join(ErrInvalidPassword, ErrPasswordTooLong)
	}
	return nil
}

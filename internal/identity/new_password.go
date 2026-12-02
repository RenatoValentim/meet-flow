package identity

import (
	_ "embed"
	"errors"
	"slices"
	"strings"
)

//go:embed common_passwords.txt
var commonPasswordList string

// ValidateNewPassword checks a password being chosen. It accepts 8 to 128 characters of any kind
// and refuses common, leaked, and repetitive values. It returns an error that matches
// ErrInvalidPassword and one of ErrPasswordTooShort, ErrPasswordTooLong, or ErrPasswordTooWellKnown.
func ValidateNewPassword(password string) error {
	if err := ValidatePassword(password); err != nil {
		return err
	}
	if isCommonPassword(password) || isRepetitive(password) || isSequentialRun(password) {
		return errors.Join(ErrInvalidPassword, ErrPasswordTooWellKnown)
	}
	return nil
}

func isCommonPassword(password string) bool {
	return slices.Contains(strings.Fields(commonPasswordList), strings.ToLower(password))
}

func isRepetitive(password string) bool {
	runes := []rune(password)
	for unit := 1; unit <= len(runes)/2; unit++ {
		if len(runes)%unit == 0 && slices.Equal(runes, slices.Repeat(runes[:unit], len(runes)/unit)) {
			return true
		}
	}
	return false
}

func isSequentialRun(password string) bool {
	runes := []rune(strings.ToLower(password))
	step := runes[1] - runes[0]
	if step != 1 && step != -1 {
		return false
	}
	for i := 1; i < len(runes); i++ {
		if runes[i]-runes[i-1] != step {
			return false
		}
	}
	return true
}

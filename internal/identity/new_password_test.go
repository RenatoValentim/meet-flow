package identity_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func TestValidateNewPasswordAcceptsAnyCharactersAtTheMinimumLength(t *testing.T) {
	accepted := []string{
		"correct horse battery staple",
		"p@ss w0rd ✓ ç",
		"x7Q!m2Zk",
		"abcabd12",
		strings.Repeat("Ab1!", 2) + "z",
	}
	for _, password := range accepted {
		if err := identity.ValidateNewPassword(password); err != nil {
			t.Errorf("%q refused: %v", password, err)
		}
	}
}

func TestValidateNewPasswordNamesTheLengthProblem(t *testing.T) {
	for _, password := range []string{"", "short", "1234567"} {
		err := identity.ValidateNewPassword(password)
		if !errors.Is(err, identity.ErrPasswordTooShort) || !errors.Is(err, identity.ErrInvalidPassword) {
			t.Errorf("%q: error = %v", password, err)
		}
	}
	err := identity.ValidateNewPassword(strings.Repeat("aB3$", 33))
	if !errors.Is(err, identity.ErrPasswordTooLong) || !errors.Is(err, identity.ErrInvalidPassword) {
		t.Errorf("long password: error = %v", err)
	}
}

func TestValidateNewPasswordRejectsCommonAndLeakedPasswords(t *testing.T) {
	for _, password := range []string{"password", "PASSWORD", "12345678", "qwertyuiop", "Iloveyou", "letmein123"} {
		err := identity.ValidateNewPassword(password)
		if !errors.Is(err, identity.ErrPasswordTooWellKnown) || !errors.Is(err, identity.ErrInvalidPassword) {
			t.Errorf("%q: error = %v", password, err)
		}
	}
}

func TestValidateNewPasswordRejectsRepetitiveValues(t *testing.T) {
	repetitive := []string{
		"aaaaaaaa", "zzzzzzzzzzzz", "abababab", "abcabcabc", "x1x1x1x1x1", "12341234",
		"1111111111111111", "abcdabcdabcdabcd", "k9#Qk9#Q",
	}
	for _, password := range repetitive {
		err := identity.ValidateNewPassword(password)
		if !errors.Is(err, identity.ErrPasswordTooWellKnown) {
			t.Errorf("%q: error = %v", password, err)
		}
	}
}

func TestValidateNewPasswordRejectsSequentialRuns(t *testing.T) {
	for _, password := range []string{"abcdefgh", "ABCDEFGHIJ", "23456789", "98765432", "zyxwvuts"} {
		err := identity.ValidateNewPassword(password)
		if !errors.Is(err, identity.ErrPasswordTooWellKnown) {
			t.Errorf("%q: error = %v", password, err)
		}
	}
}

func TestValidateNewPasswordAcceptsPartiallyRepeatedPasswords(t *testing.T) {
	for _, password := range []string{"aaaaaaab", "abababac", "abcabcabd", "12345679"} {
		if err := identity.ValidateNewPassword(password); err != nil {
			t.Errorf("%q refused: %v", password, err)
		}
	}
}

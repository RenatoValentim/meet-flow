package identity_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func TestParseEmailNormalizes(t *testing.T) {
	got, err := identity.ParseEmail("  First.Admin@NicFilms.Example ")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got != "first.admin@nicfilms.example" {
		t.Errorf("email = %s", got)
	}
}

func TestParseEmailRefusesAnythingButOneBareAddress(t *testing.T) {
	invalid := []string{
		"",
		"   ",
		"no-at-sign",
		"Name <name@nicfilms.example>",
		"one@nicfilms.example, two@nicfilms.example",
		strings.Repeat("a", 250) + "@nicfilms.example",
	}
	for _, raw := range invalid {
		if _, err := identity.ParseEmail(raw); !errors.Is(err, identity.ErrInvalidEmail) {
			t.Errorf("%q: error = %v", raw, err)
		}
	}
}

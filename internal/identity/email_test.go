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

func TestParseEmailAcceptsUpTo254Characters(t *testing.T) {
	const domain = "@nicfilms.example"
	longest := strings.Repeat("a", 254-len(domain)) + domain
	if got, err := identity.ParseEmail(longest); err != nil || string(got) != longest {
		t.Errorf("254 characters: email %q, error %v", got, err)
	}
	if _, err := identity.ParseEmail("a" + longest); !errors.Is(err, identity.ErrInvalidEmail) {
		t.Errorf("255 characters: error = %v", err)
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

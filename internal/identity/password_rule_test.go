package identity_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func TestValidatePasswordCountsCharactersNotBytes(t *testing.T) {
	accepted := []string{
		strings.Repeat("a", 8),
		strings.Repeat("a", 128),
		strings.Repeat("ç", 8),
		strings.Repeat("ç", 128),
	}
	for _, password := range accepted {
		if err := identity.ValidatePassword(password); err != nil {
			t.Errorf("length %d refused: %v", len(password), err)
		}
	}

	refused := []string{"", strings.Repeat("a", 7), strings.Repeat("ç", 7), strings.Repeat("a", 129)}
	for _, password := range refused {
		if err := identity.ValidatePassword(password); !errors.Is(err, identity.ErrInvalidPassword) {
			t.Errorf("length %d: error = %v", len(password), err)
		}
	}
}

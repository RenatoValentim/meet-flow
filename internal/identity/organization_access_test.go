package identity_test

import (
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func TestParseOrganizationIDAcceptsOnlyCanonicalIdentifiers(t *testing.T) {
	if id, err := identity.ParseOrganizationID("3f2504e0-4f89-11d3-9a0c-0305e82c3301"); err != nil || id != "3f2504e0-4f89-11d3-9a0c-0305e82c3301" {
		t.Fatalf("canonical: %q, %v", id, err)
	}
	for _, raw := range []string{"3F2504E0-4F89-11D3-9A0C-0305E82C3301", "{3f2504e0-4f89-11d3-9a0c-0305e82c3301}", "not-an-id"} {
		if _, err := identity.ParseOrganizationID(raw); !errors.Is(err, identity.ErrNotFound) {
			t.Errorf("%q: error = %v", raw, err)
		}
	}
}

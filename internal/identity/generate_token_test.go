package identity_test

import (
	"bytes"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func TestGenerateTokenReadsRandomnessAndRoundTripsThroughParse(t *testing.T) {
	token, err := identity.GenerateToken(bytes.NewReader(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	parsed, err := identity.ParseToken(string(token))
	if err != nil || parsed != token {
		t.Errorf("parsed %q, error %v", parsed, err)
	}
	other, _ := identity.GenerateToken(bytes.NewReader(bytes.Repeat([]byte{8}, 32)))
	if other == token || other.Hash() == token.Hash() {
		t.Error("different randomness produced the same token")
	}
}

func TestGenerateTokenReportsRandomnessFailure(t *testing.T) {
	if _, err := identity.GenerateToken(bytes.NewReader(nil)); err == nil {
		t.Error("no error for exhausted randomness")
	}
}

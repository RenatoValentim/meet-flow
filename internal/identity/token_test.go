package identity_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func TestParseTokenAcceptsTheCanonicalEncodingOf256Bits(t *testing.T) {
	raw := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	token, err := identity.ParseToken(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if string(token) != raw {
		t.Errorf("token = %s", token)
	}
}

func TestParseTokenRefusesAnythingElse(t *testing.T) {
	valid := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	malformed := []string{
		"",
		"short",
		valid + "A",
		valid[:42],
		valid[:42] + "B",
		strings.Repeat("!", 43),
		valid + "=",
		valid[:20] + "\n" + valid[20:],
		valid + "\r\n",
	}
	for _, raw := range malformed {
		if _, err := identity.ParseToken(raw); err == nil {
			t.Errorf("%q accepted", raw)
		}
	}
}

func TestTokenHashDiffersFromTheToken(t *testing.T) {
	raw := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	token, err := identity.ParseToken(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	hash := token.Hash()
	if strings.Contains(string(hash[:]), raw) {
		t.Error("hash contains the token")
	}
}

func FuzzParseToken(f *testing.F) {
	f.Add(base64.RawURLEncoding.EncodeToString(make([]byte, 32)))
	f.Add("")
	f.Add(strings.Repeat("=", 43))
	f.Fuzz(func(t *testing.T, raw string) {
		token, err := identity.ParseToken(raw)
		if err != nil {
			return
		}
		decoded, err := base64.RawURLEncoding.Strict().DecodeString(string(token))
		if err != nil || len(decoded) != 32 {
			t.Fatalf("accepted %q: %d bytes, error %v", raw, len(decoded), err)
		}
		if base64.RawURLEncoding.EncodeToString(decoded) != raw {
			t.Fatalf("accepted a non-canonical token %q", raw)
		}
	})
}

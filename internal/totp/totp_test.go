package totp_test

import (
	"encoding/base32"
	"net/url"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/totp"
)

func rfcSecret() []byte {
	return []byte("12345678901234567890")
}

func TestCodeMatchesRFC6238Vectors(t *testing.T) {
	vectors := []struct {
		unix int64
		code string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
	}
	for _, vector := range vectors {
		got := totp.Code(rfcSecret(), totp.StepAt(time.Unix(vector.unix, 0)))
		if got != vector.code {
			t.Errorf("code at %d = %s, want %s", vector.unix, got, vector.code)
		}
	}
}

func TestMatchToleratesOneStepEitherWay(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	current := totp.StepAt(now)

	for _, offset := range []int64{-1, 0, 1} {
		step, ok := totp.Match(rfcSecret(), totp.Code(rfcSecret(), current+offset), now, 0)
		if !ok || step != current+offset {
			t.Errorf("offset %d: step %d, ok %v", offset, step, ok)
		}
	}
	for _, offset := range []int64{-2, 2} {
		if _, ok := totp.Match(rfcSecret(), totp.Code(rfcSecret(), current+offset), now, 0); ok {
			t.Errorf("offset %d accepted", offset)
		}
	}
}

func TestMatchRefusesAStepAlreadyAccepted(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	current := totp.StepAt(now)

	if _, ok := totp.Match(rfcSecret(), totp.Code(rfcSecret(), current), now, current); ok {
		t.Error("the last accepted step was accepted again")
	}
	if _, ok := totp.Match(rfcSecret(), totp.Code(rfcSecret(), current-1), now, current); ok {
		t.Error("a step older than the last accepted one was accepted")
	}
	if _, ok := totp.Match(rfcSecret(), totp.Code(rfcSecret(), current+1), now, current); !ok {
		t.Error("a step newer than the last accepted one was refused")
	}
}

func TestMatchRefusesMalformedCodes(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	for _, code := range []string{"", "12345", "1234567", "abcdef", " 12345"} {
		if _, ok := totp.Match(rfcSecret(), code, now, 0); ok {
			t.Errorf("code %q accepted", code)
		}
	}
}

func TestProvisioningURICarriesSecretAndIdentity(t *testing.T) {
	raw := totp.ProvisioningURI("meet-flow", "admin@nicfilms.example", rfcSecret())

	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.Scheme != "otpauth" || parsed.Host != "totp" {
		t.Errorf("scheme and host = %s %s", parsed.Scheme, parsed.Host)
	}
	if parsed.Path != "/meet-flow:admin@nicfilms.example" {
		t.Errorf("label = %s", parsed.Path)
	}
	if issuer := parsed.Query().Get("issuer"); issuer != "meet-flow" {
		t.Errorf("issuer = %s", issuer)
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(parsed.Query().Get("secret"))
	if err != nil {
		t.Fatalf("decode secret: %v", err)
	}
	if string(secret) != string(rfcSecret()) {
		t.Errorf("secret = %q", secret)
	}
}

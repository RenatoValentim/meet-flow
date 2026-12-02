// Package totp implements RFC 6238 time-based one-time passwords for authenticator apps.
package totp

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"time"
)

const (
	stepSeconds    = 30
	toleranceSteps = 1
	codeModulus    = 1_000_000
	codeFormat     = "%06d"

	uriScheme      = "otpauth"
	uriHost        = "totp"
	secretParam    = "secret"
	issuerParam    = "issuer"
	labelSeparator = ":"
)

// StepAt returns the 30-second time step containing at.
func StepAt(at time.Time) int64 {
	return at.Unix() / stepSeconds
}

// Code returns the 6-digit code of secret for step.
func Code(secret []byte, step int64) string {
	counter := make([]byte, 8)
	binary.BigEndian.PutUint64(counter, uint64(step))

	mac := hmac.New(sha1.New, secret)
	mac.Write(counter)
	digest := mac.Sum(nil)

	offset := digest[len(digest)-1] & 0x0f
	truncated := binary.BigEndian.Uint32(digest[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf(codeFormat, truncated%codeModulus)
}

// Match looks for code within one step of at, considering only steps after lastAccepted. It returns
// the newest matching step and whether one was found.
func Match(secret []byte, code string, at time.Time, lastAccepted int64) (int64, bool) {
	current := StepAt(at)
	var matched int64
	found := false
	for step := current - toleranceSteps; step <= current+toleranceSteps; step++ {
		same := subtle.ConstantTimeCompare([]byte(Code(secret, step)), []byte(code)) == 1
		if same && step > lastAccepted {
			matched, found = step, true
		}
	}
	return matched, found
}

// ProvisioningURI returns the otpauth URI an authenticator app reads to enroll secret.
func ProvisioningURI(issuer, account string, secret []byte) string {
	encoded := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
	uri := url.URL{
		Scheme:   uriScheme,
		Host:     uriHost,
		Path:     "/" + issuer + labelSeparator + account,
		RawQuery: url.Values{secretParam: {encoded}, issuerParam: {issuer}}.Encode(),
	}
	return uri.String()
}

// Package logging builds the application's structured log handler, which redacts sensitive values.
package logging

import (
	"io"
	"log/slog"
	"strings"
)

const redacted = "[REDACTED]"

func sensitiveKeyParts() []string {
	return []string{"password", "token", "secret", "code", "email", "authorization", "cookie"}
}

// NewHandler returns a JSON log handler writing to w that replaces the value of every attribute
// whose key names a credential, token, code, or email.
func NewHandler(w io.Writer) slog.Handler {
	return slog.NewJSONHandler(w, &slog.HandlerOptions{ReplaceAttr: redactSensitive})
}

func redactSensitive(_ []string, attribute slog.Attr) slog.Attr {
	key := strings.ToLower(attribute.Key)
	for _, part := range sensitiveKeyParts() {
		if strings.Contains(key, part) {
			return slog.String(attribute.Key, redacted)
		}
	}
	return attribute
}

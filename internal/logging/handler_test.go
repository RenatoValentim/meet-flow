package logging_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/logging"
)

func TestHandlerRedactsSensitiveAttributes(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(logging.NewHandler(&output))

	logger.Info("event",
		slog.String("password", "value-1"),
		slog.String("session_token", "value-2"),
		slog.String("second_factor_secret", "value-3"),
		slog.String("code", "value-4"),
		slog.String("Email", "value-5"),
		slog.String("authorization", "value-6"),
		slog.Group("nested", slog.String("login_attempt_token", "value-7")),
		slog.String("route", "POST /login"),
	)

	for _, leaked := range []string{"value-1", "value-2", "value-3", "value-4", "value-5", "value-6", "value-7"} {
		if strings.Contains(output.String(), leaked) {
			t.Errorf("log contains %s: %s", leaked, output.String())
		}
	}
	if !strings.Contains(output.String(), "POST /login") {
		t.Errorf("log lost a safe attribute: %s", output.String())
	}
}

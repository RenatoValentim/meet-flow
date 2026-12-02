package main

import (
	"context"
	"log/slog"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

type backgroundMailer struct {
	mailer
	logger *slog.Logger
}

// SendRecoveryLink delivers the link after the request answers, so a request never waits for email
// and its timing cannot reveal whether the email can log in.
func (m backgroundMailer) SendRecoveryLink(ctx context.Context, message identity.RecoveryMessage) error {
	go func() {
		if err := m.mailer.SendRecoveryLink(context.WithoutCancel(ctx), message); err != nil {
			m.logger.ErrorContext(ctx, "recovery link not delivered", slog.String("error", err.Error()))
		}
	}()
	return nil
}

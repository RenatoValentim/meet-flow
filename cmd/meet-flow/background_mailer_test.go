package main

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

type blockingMailer struct {
	capturedMail
	release chan struct{}
	sent    chan identity.RecoveryMessage
}

func (b *blockingMailer) SendRecoveryLink(_ context.Context, message identity.RecoveryMessage) error {
	<-b.release
	b.sent <- message
	return errors.New("relay down")
}

func TestComponentARecoveryLinkIsSentWithoutHoldingTheRequest(t *testing.T) {
	inner := &blockingMailer{release: make(chan struct{}), sent: make(chan identity.RecoveryMessage, 1)}
	logs := &syncBuffer{}
	mailer := backgroundMailer{mailer: inner, logger: slog.New(slog.NewTextHandler(logs, nil))}

	if err := mailer.SendRecoveryLink(context.Background(), identity.RecoveryMessage{To: "a@example.com"}); err != nil {
		t.Fatalf("send: %v", err)
	}
	close(inner.release)
	select {
	case message := <-inner.sent:
		if message.To != "a@example.com" {
			t.Fatalf("sent %+v", message)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the recovery link was never sent")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(logs.String(), "recovery link not delivered") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(logs.String(), "recovery link not delivered") {
		t.Fatalf("delivery failure not logged: %q", logs.String())
	}
}

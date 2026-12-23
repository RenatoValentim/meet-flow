package directory_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
)

func FuzzInvitationTokens(f *testing.F) {
	for _, seed := range []string{"", "short", strings.Repeat("A", 43), strings.Repeat("A", 44), "%00", "é", strings.Repeat("-", 43)} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		fx := newFixture(t)
		steps := map[string]func() error{
			"view": func() error { _, err := fx.service.ViewInvitation(context.Background(), testClient, raw); return err },
			"send": func() error { return fx.service.SendEmailCode(context.Background(), testClient, raw) },
			"confirm": func() error {
				_, err := fx.service.ConfirmEmailCode(context.Background(), testClient, raw, raw)
				return err
			},
			"account": func() error {
				_, err := fx.service.SetUpAccount(context.Background(), testClient, raw, raw, goodAccount())
				return err
			},
			"accept": func() error {
				_, err := fx.service.Accept(context.Background(), testClient, raw, raw, raw)
				return err
			},
		}
		for name, step := range steps {
			err := step()
			if !errors.Is(err, directory.ErrInvitationUnavailable) {
				t.Fatalf("%s with %q: error = %v", name, raw, err)
			}
		}
	})
}

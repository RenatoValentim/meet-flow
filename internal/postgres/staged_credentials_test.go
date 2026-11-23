package postgres_test

import (
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
)

func TestIntegrationStagedCredentialsAreReadBackAndReplaced(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "a@example.com")
	first := directory.StagedCredentials{Name: "Ana", JobTitle: "", PasswordHash: "hash-1", SealedSecret: []byte("secret-1")}
	second := directory.StagedCredentials{Name: "Ana Souza", JobTitle: "Secretary", PasswordHash: "hash-2", SealedSecret: []byte("secret-2")}

	for _, credentials := range []directory.StagedCredentials{first, second} {
		if err := f.store.StageCredentials(f.ctx, invitation.ID, credentials); err != nil {
			t.Fatalf("stage: %v", err)
		}
		found, err := f.store.FindInvitation(f.ctx, hashOf(1))
		if err != nil || found.Staged == nil {
			t.Fatalf("found %+v, error %v", found, err)
		}
		got := *found.Staged
		if got.Name != credentials.Name || got.JobTitle != credentials.JobTitle ||
			got.PasswordHash != credentials.PasswordHash || string(got.SealedSecret) != string(credentials.SealedSecret) {
			t.Errorf("staged = %+v, want %+v", got, credentials)
		}
	}
}

func TestIntegrationAccountLookups(t *testing.T) {
	f := newDirectoryFixture(t)

	for email, want := range map[string]bool{"admin@nicfilms.example": true, "someone@example.com": false} {
		isAdmin, err := f.store.IsPlatformAdminEmail(f.ctx, identityEmail(email))
		if err != nil || isAdmin != want {
			t.Errorf("IsPlatformAdminEmail(%s) = %v, %v", email, isAdmin, err)
		}
		hasAccount, err := f.store.HasAccount(f.ctx, identityEmail(email))
		if err != nil || hasAccount != want {
			t.Errorf("HasAccount(%s) = %v, %v", email, hasAccount, err)
		}
	}
}

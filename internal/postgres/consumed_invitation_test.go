package postgres_test

import "testing"

func TestIntegrationAcceptanceErasesTheSecretsKeptOnTheInvitation(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "first.admin@example.com")
	_, err := f.pool.Exec(f.ctx, `UPDATE invitations SET code_hash = 'code', proof_hash = 'proof',
		staged_name = 'Ana', staged_job_title = 'Secretary', staged_password_hash = 'hash',
		staged_sealed_secret = 'sealed' WHERE id = $1`, string(invitation.ID))
	if err != nil {
		t.Fatalf("stage: %v", err)
	}

	if err := f.store.AcceptInvitation(f.ctx, f.acceptanceFor(invitation)); err != nil {
		t.Fatalf("accept: %v", err)
	}

	for _, column := range []string{
		"code_hash", "proof_hash", "staged_name", "staged_job_title", "staged_password_hash", "staged_sealed_secret",
	} {
		query := `SELECT count(*) FROM invitations WHERE id = $1 AND ` + column + ` IS NOT NULL`
		if got := f.countFor(t, query, string(invitation.ID)); got != 0 {
			t.Errorf("%s survived acceptance", column)
		}
	}
}

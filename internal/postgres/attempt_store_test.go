package postgres_test

import (
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
)

func TestIntegrationAttemptsAreCountedByScopeSubjectAndWindow(t *testing.T) {
	f := newDirectoryFixture(t)
	record := func(scope directory.AttemptScope, subject string, at time.Time) {
		if err := f.store.Record(f.ctx, scope, subject, at); err != nil {
			t.Fatalf("record: %v", err)
		}
	}
	since := storeNow().Add(-time.Hour)
	record(directory.ScopeInvitationFailure, "client-a", storeNow().Add(-30*time.Minute))
	record(directory.ScopeInvitationFailure, "client-a", storeNow().Add(-10*time.Minute))
	record(directory.ScopeInvitationFailure, "client-a", since)
	record(directory.ScopeInvitationFailure, "client-a", since.Add(-time.Minute))
	record(directory.ScopeInvitationFailure, "client-b", storeNow())
	record(directory.ScopeEmailCodeSend, "client-a", storeNow())

	window, err := f.store.Recent(f.ctx, directory.ScopeInvitationFailure, "client-a", since)

	if err != nil || window.Count != 2 || !window.Oldest.Equal(storeNow().Add(-30*time.Minute)) {
		t.Errorf("window %+v, error %v", window, err)
	}
}

func TestIntegrationAnUntouchedSubjectHasNoAttempts(t *testing.T) {
	f := newDirectoryFixture(t)
	window, err := f.store.Recent(f.ctx, directory.ScopeInvitationFailure, "nobody", storeNow())
	if err != nil || window.Count != 0 || !window.Oldest.IsZero() {
		t.Errorf("window %+v, error %v", window, err)
	}
}

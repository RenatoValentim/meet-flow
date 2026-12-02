package postgres_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func codeHashOf(seed byte) directory.CodeHash {
	var hash directory.CodeHash
	hash[0] = seed
	return hash
}

func TestIntegrationEmailCodeTriesAreClaimedUpToTheLimit(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "a@example.com")
	if err := f.store.StoreEmailCode(f.ctx, invitation.ID, codeHashOf(7), storeNow().Add(10*time.Minute)); err != nil {
		t.Fatalf("store: %v", err)
	}

	for try := range 3 {
		hash, err := f.store.ClaimEmailCodeTry(f.ctx, invitation.ID, storeNow(), 3)
		if err != nil || hash != codeHashOf(7) {
			t.Fatalf("try %d: hash %v, error %v", try, hash, err)
		}
	}
	if _, err := f.store.ClaimEmailCodeTry(f.ctx, invitation.ID, storeNow(), 3); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("fourth try: error = %v", err)
	}
}

func TestIntegrationEmailCodeConcurrentClaimsNeverExceedTheLimit(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "a@example.com")
	_ = f.store.StoreEmailCode(f.ctx, invitation.ID, codeHashOf(7), storeNow().Add(10*time.Minute))

	var group sync.WaitGroup
	var mu sync.Mutex
	granted := 0
	for range 12 {
		group.Go(func() {
			if _, err := f.store.ClaimEmailCodeTry(f.ctx, invitation.ID, storeNow(), 5); err == nil {
				mu.Lock()
				granted++
				mu.Unlock()
			}
		})
	}
	group.Wait()
	if granted != 5 {
		t.Errorf("granted %d tries", granted)
	}
}

func TestIntegrationEmailCodeExpiresAtItsInstant(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "a@example.com")
	expiry := storeNow().Add(10 * time.Minute)
	_ = f.store.StoreEmailCode(f.ctx, invitation.ID, codeHashOf(7), expiry)

	if _, err := f.store.ClaimEmailCodeTry(f.ctx, invitation.ID, expiry.Add(-time.Nanosecond), 5); err != nil {
		t.Errorf("just before: %v", err)
	}
	if _, err := f.store.ClaimEmailCodeTry(f.ctx, invitation.ID, expiry, 5); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("at expiry: error = %v", err)
	}
}

func TestIntegrationAnInvitationWithoutACodeHasNoTries(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "a@example.com")
	if _, err := f.store.ClaimEmailCodeTry(f.ctx, invitation.ID, storeNow(), 5); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("error = %v", err)
	}
}

func TestIntegrationANewEmailCodeReplacesTheOldOneAndRestoresTries(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "a@example.com")
	_ = f.store.StoreEmailCode(f.ctx, invitation.ID, codeHashOf(7), storeNow().Add(10*time.Minute))
	for range 2 {
		_, _ = f.store.ClaimEmailCodeTry(f.ctx, invitation.ID, storeNow(), 2)
	}

	_ = f.store.StoreEmailCode(f.ctx, invitation.ID, codeHashOf(8), storeNow().Add(10*time.Minute))

	hash, err := f.store.ClaimEmailCodeTry(f.ctx, invitation.ID, storeNow(), 2)
	if err != nil || hash != codeHashOf(8) {
		t.Errorf("hash %v, error %v", hash, err)
	}
}

func TestIntegrationCodesBelongToTheirOwnInvitation(t *testing.T) {
	f := newDirectoryFixture(t)
	mine := f.invite(t, 1, "a@example.com")
	other := f.newOrganization(t)
	theirs := f.invitationFor(2, "b@example.com")
	theirs.OrganizationID = other
	_ = f.store.CreateFirstAdminInvitation(f.ctx, theirs, f.recordFor(theirs))
	_ = f.store.StoreEmailCode(f.ctx, theirs.ID, codeHashOf(7), storeNow().Add(10*time.Minute))

	if _, err := f.store.ClaimEmailCodeTry(f.ctx, mine.ID, storeNow(), 5); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("error = %v", err)
	}
}

func TestIntegrationConfirmingACodeConsumesItAndStoresTheProofOnce(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "a@example.com")
	_ = f.store.StoreEmailCode(f.ctx, invitation.ID, codeHashOf(7), storeNow().Add(10*time.Minute))

	wrong, err := f.store.ConfirmEmailCode(f.ctx, invitation.ID, codeHashOf(6), hashOf(50))
	if err != nil || wrong {
		t.Fatalf("wrong hash: %v, error %v", wrong, err)
	}
	confirmed, err := f.store.ConfirmEmailCode(f.ctx, invitation.ID, codeHashOf(7), hashOf(51))
	if err != nil || !confirmed {
		t.Fatalf("confirm: %v, error %v", confirmed, err)
	}
	again, err := f.store.ConfirmEmailCode(f.ctx, invitation.ID, codeHashOf(7), hashOf(52))
	if err != nil || again {
		t.Fatalf("second confirm: %v, error %v", again, err)
	}
	found, err := f.store.FindInvitation(f.ctx, hashOf(1))
	if err != nil || !found.HasProof || found.ProofHash != hashOf(51) {
		t.Errorf("found %+v, error %v", found, err)
	}
	if _, err := f.store.ClaimEmailCodeTry(f.ctx, invitation.ID, storeNow(), 5); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("a consumed code can be claimed: %v", err)
	}
}

func TestIntegrationConcurrentConfirmationsOfOneCodeSucceedOnce(t *testing.T) {
	f := newDirectoryFixture(t)
	invitation := f.invite(t, 1, "a@example.com")
	_ = f.store.StoreEmailCode(f.ctx, invitation.ID, codeHashOf(7), storeNow().Add(10*time.Minute))

	var group sync.WaitGroup
	var mu sync.Mutex
	wins := 0
	for i := range 8 {
		group.Go(func() {
			if ok, err := f.store.ConfirmEmailCode(f.ctx, invitation.ID, codeHashOf(7), hashOf(byte(60+i))); err == nil && ok {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		})
	}
	group.Wait()
	if wins != 1 {
		t.Errorf("%d confirmations succeeded", wins)
	}
}

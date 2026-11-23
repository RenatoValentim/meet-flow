package directory_test

import (
	"context"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

type storedCode struct {
	hash    directory.CodeHash
	expires time.Time
	tries   int
}

type fakeCodes struct {
	byInvitation map[directory.InvitationID]*storedCode
	proofs       map[directory.InvitationID]identity.TokenHash
	storeErr     error
	claimErr     error
	confirmErr   error
	refuseProof  bool
}

func (f *fakeCodes) StoreEmailCode(
	_ context.Context, id directory.InvitationID, hash directory.CodeHash, expiresAt time.Time,
) error {
	if f.storeErr != nil {
		return f.storeErr
	}
	if f.byInvitation == nil {
		f.byInvitation = map[directory.InvitationID]*storedCode{}
	}
	f.byInvitation[id] = &storedCode{hash: hash, expires: expiresAt}
	return nil
}

func (f *fakeCodes) ClaimEmailCodeTry(
	_ context.Context, id directory.InvitationID, now time.Time, maxTries int,
) (directory.CodeHash, error) {
	if f.claimErr != nil {
		return directory.CodeHash{}, f.claimErr
	}
	code, found := f.byInvitation[id]
	if !found || !now.Before(code.expires) || code.tries >= maxTries {
		return directory.CodeHash{}, identity.ErrNotFound
	}
	code.tries++
	return code.hash, nil
}

func (f *fakeCodes) ConfirmEmailCode(
	_ context.Context, id directory.InvitationID, hash directory.CodeHash, proof identity.TokenHash,
) (bool, error) {
	if f.confirmErr != nil || f.refuseProof {
		return false, f.confirmErr
	}
	code, found := f.byInvitation[id]
	if !found || code.hash != hash {
		return false, nil
	}
	delete(f.byInvitation, id)
	if f.proofs == nil {
		f.proofs = map[directory.InvitationID]identity.TokenHash{}
	}
	f.proofs[id] = proof
	return true, nil
}

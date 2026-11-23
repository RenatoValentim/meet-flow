package directory

import (
	"context"
	"crypto/subtle"

	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func (s *Service) verifyProof(ctx context.Context, client string, invitation StoredInvitation, rawProof string) error {
	proof, err := identity.ParseToken(rawProof)
	if err != nil || !invitation.HasProof {
		return s.countFailure(ctx, client, ErrProofInvalid)
	}
	hash := proof.Hash()
	if subtle.ConstantTimeCompare(hash[:], invitation.ProofHash[:]) != 1 {
		return s.countFailure(ctx, client, ErrProofInvalid)
	}
	return nil
}

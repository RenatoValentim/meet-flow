package directory_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

func TestComponentAPersonWhoChoosesEmailCodesStagesNoAuthenticatorSecret(t *testing.T) {
	f := newFixture(t)
	token, proof := f.verifiedToken(t)
	input := goodAccount()
	input.SecondFactor = "email_code"

	uri, err := f.service.SetUpAccount(context.Background(), testClient, string(token), string(proof), input)

	if err != nil || uri != "" || len(f.stager.staged) != 1 || f.stager.staged[0].credentials.SealedSecret != nil {
		t.Fatalf("uri %q, staged %+v, error %v", uri, f.stager.staged, err)
	}
}

func TestComponentAnUnknownSecondFactorIsRefused(t *testing.T) {
	f := newFixture(t)
	token, proof := f.verifiedToken(t)
	input := goodAccount()
	input.SecondFactor = "sms"

	if _, err := f.service.SetUpAccount(context.Background(), testClient, string(token), string(proof), input); !errors.Is(err, identity.ErrInvalidSecondFactor) {
		t.Fatalf("error = %v", err)
	}
}

func TestComponentAPersonWhoChoseEmailCodesAcceptsWithoutAnAuthenticatorCode(t *testing.T) {
	f := newFixture(t)
	token, proof := validToken(t), validToken(t)
	invitation := liveInvitation()
	invitation.ProofHash, invitation.HasProof = proof.Hash(), true
	invitation.DepartmentID, invitation.Role = healthDepartment, directory.RoleCollaborator
	invitation.Staged = &directory.StagedCredentials{Name: "Ana Souza", PasswordHash: "stored-hash"}
	f.addInvitation(token, invitation)

	if _, err := f.service.Accept(context.Background(), testClient, string(token), string(proof), ""); err != nil {
		t.Fatalf("accept: %v", err)
	}
	acceptance := f.acceptor.accepted[0]
	if acceptance.User.SealedSecret != nil || acceptance.Membership.Role != "" || acceptance.Assignment == nil ||
		acceptance.Assignment.Department != healthDepartment || acceptance.Assignment.Role != directory.RoleCollaborator {
		t.Fatalf("acceptance %+v", acceptance)
	}
}

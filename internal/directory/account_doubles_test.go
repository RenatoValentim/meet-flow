package directory_test

import (
	"context"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
)

type stubAccounts struct {
	exists bool
	err    error
}

func (s *stubAccounts) HasAccount(context.Context, identity.Email) (bool, error) {
	return s.exists, s.err
}

type stubHasher struct{ err error }

func (h *stubHasher) Hash(_ context.Context, password string) (string, error) {
	return "hash:" + password, h.err
}

func (h *stubHasher) Verify(_ context.Context, encoded, password string) (bool, error) {
	return encoded == "hash:"+password, h.err
}

type plainSecrets struct {
	sealErr error
	openErr error
}

func (s *plainSecrets) Seal(plaintext, _ []byte) ([]byte, error) { return plaintext, s.sealErr }

func (s *plainSecrets) Open(sealed, _ []byte) ([]byte, error) { return sealed, s.openErr }

type stagedRecord struct {
	id          directory.InvitationID
	credentials directory.StagedCredentials
}

type fakeStager struct {
	staged []stagedRecord
	err    error
}

func (f *fakeStager) StageCredentials(
	_ context.Context, id directory.InvitationID, credentials directory.StagedCredentials,
) error {
	if f.err != nil {
		return f.err
	}
	f.staged = append(f.staged, stagedRecord{id, credentials})
	return nil
}

type fakeAcceptor struct {
	accepted []directory.Acceptance
	err      error
}

func (f *fakeAcceptor) AcceptInvitation(_ context.Context, acceptance directory.Acceptance) error {
	if f.err != nil {
		return f.err
	}
	f.accepted = append(f.accepted, acceptance)
	return nil
}

type fakeSessions struct {
	started []identity.UserID
	err     error
}

func (f *fakeSessions) StartSession(_ context.Context, user identity.UserID) (identity.IssuedToken, error) {
	if f.err != nil {
		return identity.IssuedToken{}, f.err
	}
	f.started = append(f.started, user)
	return identity.IssuedToken{Token: "session-of-" + identity.Token(user)}, nil
}

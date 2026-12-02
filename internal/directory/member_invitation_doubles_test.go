package directory_test

import (
	"context"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const activeOrganization organizations.ID = "8f14e45f-ceea-467f-a0e6-9f0f5d6a1b2c"

const (
	healthDepartment  = "45c48cce-2e2d-4fbd-a5c1-0a1b2c3d4e5f"
	pendingInvitation = "c9f0f895-fb98-4b91-8f1e-2c3d4e5f6a7b"
)

type fakeMembers struct {
	notAdmin bool
	adminErr error
	err      error
	created  []directory.NewInvitation
	revoked  []directory.InvitationID
	records  []audit.Record
}

func (f *fakeMembers) IsOrganizationAdmin(context.Context, organizations.Member) (bool, error) {
	return !f.notAdmin, f.adminErr
}

func (f *fakeMembers) CreateMemberInvitation(_ context.Context, invitation directory.NewInvitation, record audit.Record) error {
	if f.err != nil {
		return f.err
	}
	f.created = append(f.created, invitation)
	f.records = append(f.records, record)
	return nil
}

func (f *fakeMembers) RevokePendingInvitation(
	_ context.Context, _ organizations.ID, id directory.InvitationID, record audit.Record,
) error {
	if f.err != nil {
		return f.err
	}
	f.revoked = append(f.revoked, id)
	f.records = append(f.records, record)
	return nil
}

func organizationAdmin() organizations.Member {
	return organizations.Member{User: "admin", Organization: activeOrganization}
}

func memberInvitation() directory.MemberInvitationInput {
	return directory.MemberInvitationInput{Email: "Pessoa@Example.com", Department: healthDepartment, Role: "collaborator"}
}

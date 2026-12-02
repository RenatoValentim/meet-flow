package directory_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/audit"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

func TestComponentAnAdminInvitesAPersonToADepartment(t *testing.T) {
	f := newFixture(t)

	sent, err := f.service.InviteMember(context.Background(), organizationAdmin(), activeOrganization, memberInvitation())

	if err != nil || len(f.members.created) != 1 || len(f.mailer.invitations) != 1 {
		t.Fatalf("sent %+v, error %v", sent, err)
	}
	invitation, record := f.members.created[0], f.members.records[0]
	if invitation.Email != "pessoa@example.com" || invitation.Role != directory.RoleCollaborator ||
		invitation.DepartmentID != healthDepartment || invitation.OrganizationID != activeOrganization ||
		invitation.InvitedBy != "admin" || sent.ID != invitation.ID {
		t.Fatalf("invitation %+v", invitation)
	}
	if record.Action != audit.ActionMemberInvited || record.Actor != "admin" || record.OrganizationID != string(activeOrganization) {
		t.Fatalf("record %+v", record)
	}
}

func TestComponentAMemberInvitationIsRefused(t *testing.T) {
	cases := map[string]struct {
		setUp func(f *fixture)
		input func(in *directory.MemberInvitationInput)
		want  error
	}{
		"not an admin":         {setUp: func(f *fixture) { f.members.notAdmin = true }, want: organizations.ErrOrganizationAdminRequired},
		"invalid email":        {input: func(in *directory.MemberInvitationInput) { in.Email = "nobody" }, want: directory.ErrInvalidInviteeEmail},
		"organization role":    {input: func(in *directory.MemberInvitationInput) { in.Role = "organization_admin" }, want: directory.ErrInvalidDepartmentRole},
		"malformed department": {input: func(in *directory.MemberInvitationInput) { in.Department = "health" }, want: organizations.ErrDepartmentNotFound},
		"platform admin email": {input: func(in *directory.MemberInvitationInput) { in.Email = "nicfilms@example.com" }, want: directory.ErrPlatformAdminCannotHoldMembership},
		"email check failure":  {setUp: func(f *fixture) { f.admins.emailErr = errInfrastructure; f.rebuild() }, want: errInfrastructure},
		"store failure":        {setUp: func(f *fixture) { f.members.err = errInfrastructure }, want: errInfrastructure},
		"mail failure":         {setUp: func(f *fixture) { f.mailer.err = errInfrastructure }, want: errInfrastructure},
	}
	for name, c := range cases {
		f := newFixture(t)
		if c.setUp != nil {
			c.setUp(f)
		}
		input := memberInvitation()
		if c.input != nil {
			c.input(&input)
		}
		if _, err := f.service.InviteMember(context.Background(), organizationAdmin(), activeOrganization, input); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
		if len(f.mailer.invitations) != 0 {
			t.Errorf("%s: an Invitation was emailed", name)
		}
	}
}

func TestComponentAnAdminRevokesAPendingInvitation(t *testing.T) {
	f := newFixture(t)

	err := f.service.RevokeMemberInvitation(context.Background(), organizationAdmin(), activeOrganization, pendingInvitation)

	if err != nil || len(f.members.revoked) != 1 || f.members.revoked[0] != pendingInvitation {
		t.Fatalf("revoked %v, error %v", f.members.revoked, err)
	}
	if record := f.members.records[0]; record.Action != audit.ActionInvitationRevoked || record.Actor != "admin" {
		t.Fatalf("record %+v", record)
	}
}

func TestComponentARevocationIsRefused(t *testing.T) {
	cases := map[string]struct {
		setUp      func(f *fixture)
		invitation string
		want       error
	}{
		"not an admin":  {setUp: func(f *fixture) { f.members.notAdmin = true }, invitation: pendingInvitation, want: organizations.ErrOrganizationAdminRequired},
		"malformed":     {invitation: "C9F0F895-FB98-4B91-8F1E-2C3D4E5F6A7B", want: directory.ErrInvitationNotFound},
		"store failure": {setUp: func(f *fixture) { f.members.err = errInfrastructure }, invitation: pendingInvitation, want: errInfrastructure},
	}
	for name, c := range cases {
		f := newFixture(t)
		if c.setUp != nil {
			c.setUp(f)
		}
		err := f.service.RevokeMemberInvitation(context.Background(), organizationAdmin(), activeOrganization, c.invitation)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
}

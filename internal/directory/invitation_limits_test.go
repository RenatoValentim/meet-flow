package directory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
)

const organizationInvitationScope directory.AttemptScope = "invitation_sent_organization"

func TestComponentAnOrganizationSendsAtMostOneHundredInvitationsADay(t *testing.T) {
	f := newFixture(t)
	for range 100 {
		f.limiter.events = append(f.limiter.events, attemptEvent{organizationInvitationScope, string(activeOrganization), f.clock.Now().Add(-23 * time.Hour)})
	}

	_, err := f.service.InviteMember(context.Background(), organizationAdmin(), activeOrganization, memberInvitation())

	var limited *directory.TooManyAttemptsError
	if !errors.As(err, &limited) || len(f.mailer.invitations) != 0 {
		t.Fatalf("error %v, invitations %d", err, len(f.mailer.invitations))
	}
}

func TestComponentASentInvitationCountsForTheOrganization(t *testing.T) {
	f := newFixture(t)

	if _, err := f.service.InviteMember(context.Background(), organizationAdmin(), activeOrganization, memberInvitation()); err != nil {
		t.Fatalf("invite: %v", err)
	}

	if got := f.limiter.count(organizationInvitationScope, string(activeOrganization)); got != 1 {
		t.Fatalf("organization count = %d", got)
	}
}

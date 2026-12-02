package directory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/directory"
)

func TestComponentViewInvitationShowsWhoInvitedToWhichOrganizationWithWhichRole(t *testing.T) {
	f := newFixture(t)
	token := validToken(t)
	f.addInvitation(token, liveInvitation())

	view, err := f.service.ViewInvitation(context.Background(), testClient, string(token))

	want := directory.InvitationView{
		OrganizationName: "Prefeitura de Exemplo", Role: directory.RoleOrganizationAdmin,
		InvitedBy: "nicfilms@example.com", ExpiresAt: testNow().Add(24 * time.Hour),
	}
	if err != nil || view != want {
		t.Errorf("view %+v, error %v", view, err)
	}
	if len(f.limiter.events) != 0 {
		t.Error("looking at an invitation recorded a failure")
	}
}

func TestComponentViewInvitationRefusesUnusableLinksAndCountsThemAgainstTheClient(t *testing.T) {
	f := newFixture(t)
	consumed := validToken(t)
	spent := liveInvitation()
	spent.Usable = false
	f.addInvitation(consumed, spent)
	cases := map[string]string{
		"unknown":   string(validToken(t)),
		"malformed": "not-a-token",
		"empty":     "",
		"spent":     string(consumed),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			before := f.limiter.count(directory.ScopeInvitationFailure, testClient)
			_, err := f.service.ViewInvitation(context.Background(), testClient, raw)
			if !errors.Is(err, directory.ErrInvitationUnavailable) {
				t.Errorf("error = %v", err)
			}
			if got := f.limiter.count(directory.ScopeInvitationFailure, testClient); got != before+1 {
				t.Errorf("failures went from %d to %d", before, got)
			}
		})
	}
}

func TestComponentViewInvitationSaysWhenTheInvitationExpired(t *testing.T) {
	f := newFixture(t)
	token := validToken(t)
	expired := liveInvitation()
	expired.ExpiresAt = testNow()
	f.addInvitation(token, expired)

	_, err := f.service.ViewInvitation(context.Background(), testClient, string(token))

	if !errors.Is(err, directory.ErrInvitationExpired) || len(f.limiter.events) != 0 {
		t.Errorf("error %v, failures %d", err, len(f.limiter.events))
	}
	expired.ExpiresAt = testNow().Add(time.Nanosecond)
	f.addInvitation(token, expired)
	if _, err := f.service.ViewInvitation(context.Background(), testClient, string(token)); err != nil {
		t.Errorf("an invitation expiring in a nanosecond is still valid: %v", err)
	}
}

func TestComponentViewInvitationStopsClientsWithTooManyFailuresAndSaysWhenToRetry(t *testing.T) {
	f := newFixture(t)
	token := validToken(t)
	f.addInvitation(token, liveInvitation())
	for i := range 20 {
		f.limiter.events = append(f.limiter.events, attemptEvent{
			directory.ScopeInvitationFailure, testClient, testNow().Add(-time.Duration(10+i) * time.Minute),
		})
	}

	_, err := f.service.ViewInvitation(context.Background(), testClient, string(token))

	var limited *directory.TooManyAttemptsError
	if !errors.As(err, &limited) {
		t.Fatalf("error = %v", err)
	}
	if want := 60*time.Minute - 29*time.Minute; limited.RetryAfter != want {
		t.Errorf("retry after %v, want %v", limited.RetryAfter, want)
	}
}

func TestComponentViewInvitationLetsAClientWithNineteenFailuresTry(t *testing.T) {
	f := newFixture(t)
	token := validToken(t)
	f.addInvitation(token, liveInvitation())
	for range 19 {
		f.limiter.events = append(f.limiter.events, attemptEvent{directory.ScopeInvitationFailure, testClient, testNow().Add(-time.Minute)})
	}
	f.limiter.events = append(f.limiter.events,
		attemptEvent{directory.ScopeInvitationFailure, testClient, testNow().Add(-61 * time.Minute)},
		attemptEvent{directory.ScopeInvitationFailure, "198.51.100.1", testNow().Add(-time.Minute)},
	)
	if _, err := f.service.ViewInvitation(context.Background(), testClient, string(token)); err != nil {
		t.Errorf("error = %v", err)
	}
}

func TestComponentViewInvitationReportsInfrastructureFailures(t *testing.T) {
	token := validToken(t)
	arrangements := map[string]func(*fixture, string) string{
		"limiter":        func(f *fixture, raw string) string { f.limiter.recentErr = errInfrastructure; return raw },
		"find":           func(f *fixture, raw string) string { f.finder.err = errInfrastructure; return raw },
		"record failure": func(f *fixture, _ string) string { f.limiter.recordErr = errInfrastructure; return "bad" },
	}
	for name, arrange := range arrangements {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.addInvitation(token, liveInvitation())
			raw := arrange(f, string(token))
			if _, err := f.service.ViewInvitation(context.Background(), testClient, raw); !errors.Is(err, errInfrastructure) {
				t.Errorf("error = %v", err)
			}
		})
	}
}

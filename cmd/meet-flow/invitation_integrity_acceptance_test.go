package main

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func TestAcceptanceConcurrentAcceptancesCreateOneMembership(t *testing.T) {
	o := newOnboarding(t)
	token := o.invitedToken(t)
	proof := o.confirmEmail(t, token)
	body := codeBody(o.h.code(o.setUpAccount(t, token, proof)))

	var group sync.WaitGroup
	var mu sync.Mutex
	created := 0
	for range 6 {
		group.Go(func() {
			res := o.h.request(http.MethodPost, "/invitations/"+token+"/acceptance", proof, body)
			if res.status == http.StatusCreated {
				mu.Lock()
				created++
				mu.Unlock()
			}
		})
	}
	group.Wait()

	var memberships int
	if err := o.h.pool.QueryRow(context.Background(), `SELECT count(*) FROM memberships`).Scan(&memberships); err != nil {
		t.Fatalf("count: %v", err)
	}
	if created != 1 || memberships != 1 {
		t.Errorf("%d acceptances answered 201, %d memberships", created, memberships)
	}
}

func TestFunctionalInvitationSecretsNeverReachTheLogsOrTheDatabaseInTheClear(t *testing.T) {
	o := newOnboarding(t)
	token := o.invitedToken(t)
	proof := o.confirmEmail(t, token)
	code := o.h.mail.lastCode().Code
	secret := o.setUpAccount(t, token, proof)
	o.h.request(http.MethodPost, "/invitations/"+token+"/acceptance", proof, codeBody(o.h.code(secret)))

	var dump string
	err := o.h.pool.QueryRow(context.Background(), `SELECT
		(SELECT string_agg(i::text, ' ') FROM invitations i) || ' ' ||
		(SELECT string_agg(u::text, ' ') FROM users u) || ' ' ||
		COALESCE((SELECT string_agg(encode(staged_sealed_secret, 'escape'), ' ') FROM invitations), '')`).Scan(&dump)
	if err != nil {
		t.Fatalf("dump: %v", err)
	}
	for _, sensitive := range []string{token, proof, strongPassword, string(secret)} {
		if strings.Contains(dump, sensitive) {
			t.Errorf("database holds %q", sensitive)
		}
	}
	logs := o.h.logs.String()
	for _, sensitive := range []string{token, proof, code, strongPassword, "first.admin@exemplo.example"} {
		if strings.Contains(logs, sensitive) {
			t.Errorf("logs contain %q", sensitive)
		}
	}
}

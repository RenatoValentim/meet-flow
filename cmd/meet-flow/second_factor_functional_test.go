package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/totp"
)

func TestFunctionalLoginAttemptExpiresAfterTenMinutes(t *testing.T) {
	h := newHarness(t)
	secret := h.createFirstAdmin()
	attempt := h.beginLogin()

	h.clock.advance(10 * time.Minute)

	res := h.request(http.MethodPost, secondFactorPath, attempt, codeBody(h.code(secret)))
	if res.status != http.StatusUnauthorized || res.errorCode(t) != attemptEnded {
		t.Fatalf("status %d: %s", res.status, res.body)
	}
}

func TestFunctionalLoginAttemptWorksOnlyOnce(t *testing.T) {
	h := newHarness(t)
	secret := h.createFirstAdmin()
	attempt := h.beginLogin()
	if res := h.request(http.MethodPost, secondFactorPath, attempt, codeBody(h.code(secret))); res.status != http.StatusCreated {
		t.Fatalf("first use status %d", res.status)
	}

	h.clock.advance(30 * time.Second)

	res := h.request(http.MethodPost, secondFactorPath, attempt, codeBody(h.code(secret)))
	if res.status != http.StatusUnauthorized || res.errorCode(t) != attemptEnded {
		t.Fatalf("second use status %d: %s", res.status, res.body)
	}
}

func TestFunctionalAuthenticatorCodeIsAcceptedOnlyOnce(t *testing.T) {
	h := newHarness(t)
	secret := h.createFirstAdmin()
	code := h.code(secret)
	first := h.beginLogin()
	if res := h.request(http.MethodPost, secondFactorPath, first, codeBody(code)); res.status != http.StatusCreated {
		t.Fatalf("first use status %d", res.status)
	}

	second := h.beginLogin()
	res := h.request(http.MethodPost, secondFactorPath, second, codeBody(code))

	if res.status != http.StatusUnauthorized || res.errorCode(t) != wrongCode {
		t.Fatalf("replayed code: status %d: %s", res.status, res.body)
	}
}

func TestFunctionalAuthenticatorCodeToleratesOneTimeStep(t *testing.T) {
	h := newHarness(t)
	secret := h.createFirstAdmin()
	step := totp.StepAt(h.clock.Now())

	tooOld := h.request(http.MethodPost, secondFactorPath, h.beginLogin(), codeBody(totp.Code(secret, step-2)))
	if tooOld.status != http.StatusUnauthorized {
		t.Errorf("code two steps old: status %d", tooOld.status)
	}
	tooNew := h.request(http.MethodPost, secondFactorPath, h.beginLogin(), codeBody(totp.Code(secret, step+2)))
	if tooNew.status != http.StatusUnauthorized {
		t.Errorf("code two steps ahead: status %d", tooNew.status)
	}
	previous := h.request(http.MethodPost, secondFactorPath, h.beginLogin(), codeBody(totp.Code(secret, step-1)))
	if previous.status != http.StatusCreated {
		t.Errorf("code one step old: status %d", previous.status)
	}
	next := h.request(http.MethodPost, secondFactorPath, h.beginLogin(), codeBody(totp.Code(secret, step+1)))
	if next.status != http.StatusCreated {
		t.Errorf("code one step ahead: status %d", next.status)
	}
}

func TestFunctionalFiveWrongCodesRestartTheLogin(t *testing.T) {
	h := newHarness(t)
	secret := h.createFirstAdmin()
	attempt := h.beginLogin()
	wrong := differentCode(h.code(secret))

	for try := 1; try <= 4; try++ {
		res := h.request(http.MethodPost, secondFactorPath, attempt, codeBody(wrong))
		if res.status != http.StatusUnauthorized || res.errorCode(t) != wrongCode {
			t.Fatalf("try %d: status %d: %s", try, res.status, res.body)
		}
	}
	fifth := h.request(http.MethodPost, secondFactorPath, attempt, codeBody(wrong))
	if fifth.status != http.StatusUnauthorized || fifth.errorCode(t) != attemptEnded {
		t.Fatalf("fifth try: status %d: %s", fifth.status, fifth.body)
	}

	right := h.request(http.MethodPost, secondFactorPath, attempt, codeBody(h.code(secret)))
	if right.status != http.StatusUnauthorized || right.errorCode(t) != attemptEnded {
		t.Fatalf("right code after the limit: status %d: %s", right.status, right.body)
	}
	if res := h.request(http.MethodPost, secondFactorPath, h.beginLogin(), codeBody(h.code(secret))); res.status != http.StatusCreated {
		t.Fatalf("a restarted login was refused: status %d", res.status)
	}
}

func TestFunctionalSessionTokenCannotActAsALoginAttempt(t *testing.T) {
	h := newHarness(t)
	secret := h.createFirstAdmin()
	session := h.logIn(secret)
	h.clock.advance(30 * time.Second)

	res := h.request(http.MethodPost, secondFactorPath, session, codeBody(h.code(secret)))

	if res.status != http.StatusUnauthorized || res.errorCode(t) != attemptEnded {
		t.Fatalf("status %d: %s", res.status, res.body)
	}
}

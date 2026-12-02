package identity

import (
	"context"
	"strings"
	"time"

	"github.com/RenatoValentim/meet-flow/internal/ratelimit"
)

const subjectSeparator = "|"

func loginEmailClientRule() ratelimit.Rule {
	return ratelimit.Rule{Scope: "login_failure_email_client", Limit: 5, Window: 15 * time.Minute}
}

func loginEmailRule() ratelimit.Rule {
	return ratelimit.Rule{Scope: "login_failure_email", Limit: 20, Window: time.Hour}
}

func loginClientRule() ratelimit.Rule {
	return ratelimit.Rule{Scope: "login_failure_client", Limit: 50, Window: 15 * time.Minute}
}

func secondFactorUserRule() ratelimit.Rule {
	return ratelimit.Rule{Scope: "second_factor_failure_user", Limit: 10, Window: time.Hour}
}

func loginCodeSendRule() ratelimit.Rule {
	return ratelimit.Rule{Scope: "login_code_send_user", Limit: 3, Window: 15 * time.Minute}
}

func recoveryEmailRule() ratelimit.Rule {
	return ratelimit.Rule{Scope: "recovery_request_email", Limit: 3, Window: time.Hour}
}

func recoveryClientRule() ratelimit.Rule {
	return ratelimit.Rule{Scope: "recovery_request_client", Limit: 10, Window: time.Hour}
}

type limitedSubject struct {
	rule    ratelimit.Rule
	subject string
}

func emailKey(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func loginSubjects(ctx context.Context, rawEmail string) []limitedSubject {
	email, client := emailKey(rawEmail), ratelimit.ClientOf(ctx)
	return []limitedSubject{
		{loginEmailClientRule(), email + subjectSeparator + client},
		{loginEmailRule(), email},
		{loginClientRule(), client},
	}
}

func recoverySubjects(ctx context.Context, rawEmail string) []limitedSubject {
	return []limitedSubject{{recoveryEmailRule(), emailKey(rawEmail)}, {recoveryClientRule(), ratelimit.ClientOf(ctx)}}
}

func (s *Service) checkAll(ctx context.Context, subjects []limitedSubject) error {
	now := s.Clock.Now()
	for _, limited := range subjects {
		if err := ratelimit.Check(ctx, s.Limits, limited.rule, limited.subject, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) recordAll(ctx context.Context, subjects []limitedSubject) error {
	now := s.Clock.Now()
	for _, limited := range subjects {
		if err := ratelimit.Record(ctx, s.Limits, limited.rule, limited.subject, now); err != nil {
			return err
		}
	}
	return nil
}
